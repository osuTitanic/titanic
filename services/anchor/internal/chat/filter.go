package chat

import (
	"log/slog"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/osuTitanic/titanic/internal/repositories"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// ChatFilter compiles and applies database-backed chat filters to messages.
type ChatFilter struct {
	filters []compiledFilter
	logger  *slog.Logger
}

type compiledFilter struct {
	name        string
	pattern     *regexp.Regexp
	replacement string
	block       bool
	timeout     time.Duration
}

func NewChatFilter() *ChatFilter {
	return &ChatFilter{logger: slog.Default().With("component", "ChatFilter")}
}

// Len returns the number of loaded filters.
func (filter *ChatFilter) Len() int {
	return len(filter.filters)
}

// Populate loads and compiles all chat filters from the repository.
func (filter *ChatFilter) Populate(repo *repositories.ChatFilterRepository) error {
	rows, err := repo.All()
	if err != nil {
		return err
	}

	compiled := make([]compiledFilter, 0, len(rows))

	for _, row := range rows {
		pattern, err := regexp.Compile("(?i)" + row.Pattern)
		if err != nil {
			filter.logger.Warn("Failed to compile chat filter pattern", "name", row.Name, "error", err)
			continue
		}

		replacement := row.Name
		if row.Replacement != nil && *row.Replacement != "" {
			replacement = *row.Replacement
		}

		timeout := 60 * time.Second
		if row.BlockTimeoutDuration != nil && *row.BlockTimeoutDuration > 0 {
			timeout = time.Duration(*row.BlockTimeoutDuration) * time.Second
		}

		compiled = append(compiled, compiledFilter{
			name:        row.Name,
			pattern:     pattern,
			replacement: replacement,
			block:       row.Block,
			timeout:     timeout,
		})
	}

	filter.filters = compiled
	filter.logger.Info("Loaded & compiled chat filters", "count", len(compiled))
	return nil
}

// Apply yeets all filters through the message and returns the filtered text.
// If a blocking filter was matched -> blocked is true and timeout is the silence duration.
func (filter *ChatFilter) Apply(message string) (filtered string, timeout time.Duration, blocked bool) {
	for _, entry := range filter.filters {
		// Process the filter & preserve the casing of the original
		updated := entry.pattern.ReplaceAllStringFunc(message, func(match string) string {
			return processMatch(match, entry.replacement)
		})

		isFiltered := updated != message
		message = updated

		if isFiltered && entry.block {
			return message, entry.timeout, true
		}
	}
	return message, 0, false
}

func processMatch(original, replacement string) string {
	if original == "" || replacement == "" {
		return replacement
	}

	// preserve the casing of the original for the replacement

	if isLower(original) {
		return strings.ToLower(replacement)
	}
	if isUpper(original) {
		return strings.ToUpper(replacement)
	}
	if isTitle(original) {
		return cases.Title(language.Und).String(replacement)
	}

	return replacement
}

// python had a built-in method for these
// go does not, unfortunately... :(
// so here is our scuffed implementation!!

func isLower(s string) bool {
	hasCase := false
	for _, r := range s {
		if unicode.IsUpper(r) || unicode.IsTitle(r) {
			return false
		}
		if unicode.IsLower(r) {
			hasCase = true
		}
	}
	return hasCase
}

func isUpper(s string) bool {
	hasCase := false
	for _, r := range s {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) || unicode.IsTitle(r) {
			hasCase = true
		}
	}
	return hasCase
}

func isTitle(s string) bool {
	hasCase := false
	prevCased := false

	for _, r := range s {
		if unicode.IsUpper(r) || unicode.IsTitle(r) {
			if prevCased {
				return false
			}
			hasCase = true
			prevCased = true
		} else if unicode.IsLower(r) {
			if !prevCased {
				return false
			}
			hasCase = true
			prevCased = true
		} else {
			prevCased = false
		}
	}
	return hasCase
}
