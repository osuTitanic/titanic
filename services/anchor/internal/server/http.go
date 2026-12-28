package server

import (
	_ "embed"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	internal "github.com/osuTitanic/titanic/internal/server"
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
	"github.com/osuTitanic/titanic/services/anchor/internal/server/queue"
)

// TODO: Try to abstract this http server a bit more.
// 		 Seems kinda impossible right now given that we rely on
// 		 bancho.SessionId and the osu-specific headers like cho-token...
//
// 		 Maybe we could push some code of it away into clients/osu
// 		 -> connection_http.go, but we'll see. For now this is alright.

//go:embed index.html
var anchorWebResponse []byte

const (
	httpReadHeaderTimeout = 5 * time.Second
	httpReadTimeout       = 30 * time.Second
	httpWriteTimeout      = 30 * time.Second
	httpIdleTimeout       = 2 * time.Minute
	httpClosedAdapterTTL  = 30 * time.Second
)

type HttpServer struct {
	handler        ConnectionHandler[*Context]
	logger         *slog.Logger
	contextFactory ContextFactory

	mu       sync.RWMutex
	adapters map[bancho.SessionId]*queue.PollingAdapter
}

func NewHttpServer(name string, handler ConnectionHandler[*Context], contextFactory ContextFactory) Server {
	return &HttpServer{
		logger:         slog.Default().With("component", name),
		handler:        handler,
		contextFactory: contextFactory,
		adapters:       make(map[bancho.SessionId]*queue.PollingAdapter),
	}
}

func (s *HttpServer) SetConnectionHandler(handler ConnectionHandler[*Context]) {
	if handler == nil {
		panic("handler is nil")
	}
	s.handler = handler
}

func (s *HttpServer) Serve(bind string) error {
	if s.handler == nil {
		return errors.New("connection handler not set")
	}

	listener, err := net.Listen("tcp", bind)
	if err != nil {
		return err
	}
	defer listener.Close()

	httpServer := &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: httpReadHeaderTimeout,
		ReadTimeout:       httpReadTimeout,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       httpIdleTimeout,
	}

	s.logger.Info(
		"Listening for connections",
		"bind", bind,
	)
	return httpServer.Serve(listener)
}

func (s *HttpServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleGet)
	mux.HandleFunc("POST /{$}", s.handlePost)
	return mux
}

func (s *HttpServer) handleGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Server", "bancho")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Connection", "close")
	w.WriteHeader(http.StatusOK)
	w.Write(anchorWebResponse)
}

func (s *HttpServer) handlePost(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Server", "bancho")

	token := strings.TrimSpace(r.Header.Get("osu-token"))
	if token == "" {
		s.handleSessionCreation(w, r)
		return
	}

	s.handleSession(w, r, bancho.SessionId(token))
}

func (s *HttpServer) handleSessionCreation(w http.ResponseWriter, r *http.Request) {
	adapter := queue.NewPollingAdapter()
	adapter.Attach(r.Body, w)

	ctx := s.contextFactory()
	ctx.Adapter = adapter
	ctx.Identifier = internal.GetRequestIP(r)
	ctx.Protocol = ProtocolTypeHttp

	defer func() {
		if err := adapter.Flush(); err != nil {
			s.logger.Debug("Failed to flush login response", "ip", ctx.Identifier, "err", err)
		}

		if ctx.SessionId == "" {
			adapter.Discard()
			return
		}
		if adapter.Closed() && !adapter.HasPending() {
			s.removeAdapter(ctx.SessionId, adapter)
			adapter.Discard()
		}
	}()

	// Process the login request
	s.handler(ctx)

	if ctx.SessionId == "" {
		// Login failed :(
		w.Header().Set("cho-token", "no")
		adapter.Close()
		return
	}

	// Login success :)
	w.Header().Set("cho-token", string(ctx.SessionId))
	w.Header().Set("cho-protocol", strconv.Itoa(ctx.ProtocolVersion))

	if !adapter.Closed() {
		// Register this adapter for future use
		s.registerAdapter(ctx.SessionId, adapter)
	}
}

func (s *HttpServer) handleSession(w http.ResponseWriter, r *http.Request, sessionId bancho.SessionId) {
	adapter, closed := s.lookupAdapter(sessionId)
	if closed {
		// Adapter was already closed
		// -> Flush remaining packets & close queue
		adapter.Attach(r.Body, w)
		adapter.Flush()
		adapter.Discard()
		return
	}

	temporary := adapter == nil
	if temporary {
		// Session was not found, server most likely restarted
		// We'll let the connection handler handle this case (sending a restart packet)
		adapter = queue.NewPollingAdapter()
	}

	adapter.Attach(r.Body, w)

	ctx := s.contextFactory()
	ctx.Adapter = adapter
	ctx.Identifier = internal.GetRequestIP(r)
	ctx.Protocol = ProtocolTypeHttp
	ctx.SessionId = sessionId

	defer func() {
		if err := adapter.Flush(); err != nil {
			s.logger.Debug("Failed to flush response", "ip", ctx.Identifier, "err", err)
		}

		if temporary {
			adapter.Discard()
			return
		}
		if adapter.Closed() && !adapter.HasPending() {
			s.removeAdapter(sessionId, adapter)
			adapter.Discard()
		}
	}()

	s.handler(ctx)
}

func (s *HttpServer) lookupAdapter(sessionId bancho.SessionId) (adapter *queue.PollingAdapter, closed bool) {
	s.mu.RLock()
	adapter = s.adapters[sessionId]
	s.mu.RUnlock()

	if adapter == nil {
		// Adapter was not found, server was most likely restarted
		// We'll let the connection handler handle this case
		return adapter, false
	}
	if !adapter.Closed() {
		// Adapter found & was not closed
		// Request can be handled just fine
		return adapter, false
	}

	//
	// Connection was closed
	//
	// We still want to write the remaining data to the response body,
	// so we'll remove the adapter from our map & return it for writing the remaining data

	s.mu.Lock()
	if s.adapters[sessionId] != adapter {
		// Adapter was already removed
		s.mu.Unlock()
		return nil, false
	}
	// Remove the adapter
	delete(s.adapters, sessionId)
	s.mu.Unlock()

	if !adapter.HasPending() {
		// No more data -> close the queue
		adapter.Discard()
		return nil, false
	}
	return adapter, true
}

func (s *HttpServer) registerAdapter(sessionId bancho.SessionId, adapter *queue.PollingAdapter) {
	var closeOnce sync.Once
	onClose := func() {
		closeOnce.Do(func() {
			s.onAdapterClose(sessionId, adapter)
		})
	}

	s.mu.Lock()
	s.adapters[sessionId] = adapter
	s.mu.Unlock()

	adapter.SetOnClose(onClose)

	if adapter.Closed() {
		onClose()
	}
}

func (s *HttpServer) removeAdapter(sessionId bancho.SessionId, adapter *queue.PollingAdapter) {
	s.mu.Lock()
	adapterExists := s.adapters[sessionId] == adapter
	delete(s.adapters, sessionId)
	s.mu.Unlock()

	if adapterExists {
		// Close the queue & drop all packets
		adapter.Discard()
	}
}

func (s *HttpServer) onAdapterClose(sessionId bancho.SessionId, adapter *queue.PollingAdapter) {
	if !adapter.HasPending() {
		// Nothing to write anymore!
		s.removeAdapter(sessionId, adapter)
		return
	}

	// Keep the closed adapter briefly so the client can write remaining packets
	time.AfterFunc(httpClosedAdapterTTL, func() {
		s.removeAdapter(sessionId, adapter)
	})
}
