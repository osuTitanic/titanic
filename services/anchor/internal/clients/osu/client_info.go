package osu

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/osuTitanic/titanic/internal/clients"
)

// Empty client hash used for versions before b1661
const GenericClientHash = "f851f55ba1a84e37c4e03439954dcb09::d41d8cd98f00b204e9800998ecf8427e:ad921d60486366258809553a3db49a4a:ad921d60486366258809553a3db49a4a"

// Regex to identify any osu! version string
// TODO: Move this to constants -> regexes
var VersionRegex = regexp.MustCompile(
	`^b` + // version always starts with "b"
		`(?P<build_number>[0-9]{3,8})` + // either commit number or build date
		`(?:\.(?P<revision>[0-9]+))?` + // either a letter or a number
		`(?:\.?(?P<stream>[a-z]+(?:\.[a-z]+)*))?` + // cuttingedge, beta, ...
		`$`,
)

type ClientVersion struct {
	Build    int
	Revision string
	Stream   string

	match string
}

func (version *ClientVersion) ToInternal() clients.Version {
	return clients.Version{
		Date:   version.Build,
		Stream: version.Stream,
	}
}

func (version *ClientVersion) Identifier() string {
	if version.Stream != "" {
		return version.Stream
	}
	return "stable"
}

func (version *ClientVersion) String() string {
	if version.match != "" {
		return version.match
	}

	var result strings.Builder
	result.WriteByte('b')
	result.WriteString(strconv.Itoa(version.Build))

	// Revision can either be a number-based
	// revision (e.g. .2, .3, ...) or a letter-based
	// revision (e.g. a, b, c, ...)
	if version.Revision != "" {
		if isNumber(version.Revision) {
			result.WriteByte('.')
		}
		result.WriteString(version.Revision)
	}

	// Stream can be e.g. cuttingedge, beta, ...
	if version.Stream != "" {
		result.WriteString(version.Stream)
	}
	return result.String()
}

func NewClientVersion(input string) (*ClientVersion, error) {
	matches := VersionRegex.FindStringSubmatch(input)
	if matches == nil {
		return nil, fmt.Errorf("invalid version: %q", input)
	}

	versionString := matches[VersionRegex.SubexpIndex("build_number")]
	revision := matches[VersionRegex.SubexpIndex("revision")]
	stream := matches[VersionRegex.SubexpIndex("stream")]

	version, err := strconv.Atoi(versionString)
	if err != nil {
		return nil, fmt.Errorf("invalid version date: %s", versionString)
	}

	return &ClientVersion{
		Build:    version,
		Revision: revision,
		Stream:   stream,
		match:    input,
	}, nil
}

type ClientHash struct {
	ExecutableChecksum    string
	Adapters              []string
	AdaptersChecksum      string
	RegistryKeyChecksum   string
	DiskSignatureChecksum string
}

func (hash *ClientHash) IsWine() bool {
	return slices.Contains(hash.Adapters, "runningunderwine")
}

func (hash *ClientHash) IsEmpty() bool {
	return hash.EmptyAdapters() && hash.UnknownUniqueIDs()
}

func (hash *ClientHash) EmptyAdapters() bool {
	return hash.AdaptersChecksum == "d41d8cd98f00b204e9800998ecf8427e" && len(hash.Adapters) <= 0
}

func (hash *ClientHash) UnknownUniqueIDs() bool {
	return hash.RegistryKeyChecksum == "ad921d60486366258809553a3db49a4a" && hash.DiskSignatureChecksum == "ad921d60486366258809553a3db49a4a"
}

func (hash *ClientHash) String() string {
	return strings.Join([]string{
		hash.ExecutableChecksum,
		strings.Join(hash.Adapters, "."),
		hash.AdaptersChecksum,
		hash.RegistryKeyChecksum,
		hash.DiskSignatureChecksum,
	}, ":")
}

func NewClientHash(input string) (*ClientHash, error) {
	args := strings.Split(input, ":")

	if len(args) < 3 {
		return nil, fmt.Errorf("invalid client hash: '%s'", input)
	}

	// Executable hash & mac addresses have to be present
	// starting from version b1661 and onwards
	executableChecksum := args[0]
	adaptersString := args[1]
	adaptersChecksum := args[2]

	if adaptersChecksum == "" {
		// Ensure adapters checksum has a value
		adaptersChecksumRaw := md5.Sum([]byte(adaptersString))
		adaptersChecksum = hex.EncodeToString(adaptersChecksumRaw[:])
	}

	// Adapters are separated by "." and may be empty
	adapters := strings.Split(adaptersString, ".")
	if len(adaptersString) <= 0 {
		adapters = []string{}
	}

	// Hardware IDs are not always present, but
	// should be starting from b20120506 and onwards
	registryKeyChecksum := "ad921d60486366258809553a3db49a4a"
	diskSignatureChecksum := "ad921d60486366258809553a3db49a4a"

	if len(args) > 3 {
		registryKeyChecksum = args[3]
	}
	if len(args) > 4 {
		diskSignatureChecksum = args[4]
	}

	return &ClientHash{
		ExecutableChecksum:    executableChecksum,
		Adapters:              adapters,
		AdaptersChecksum:      adaptersChecksum,
		RegistryKeyChecksum:   registryKeyChecksum,
		DiskSignatureChecksum: diskSignatureChecksum,
	}, nil
}

type ClientInfo struct {
	Version       ClientVersion
	Identifier    ClientHash
	Timezone      int
	DisplayCity   bool
	FriendOnlyDMs *bool

	// Modded clients can specify a custom protocol
	// version to make use of newer features.
	// This is not a feature on the official clients.
	ProtocolVersion int
}

func (info *ClientInfo) SupportsClientHash() bool {
	return info.Version.Build >= 1661
}

func (info *ClientInfo) SupportsUniqueIDs() bool {
	return info.Version.Build >= 20120506
}

func (info *ClientInfo) SupportsMarkAsRead() bool {
	return info.Version.Build >= 20191220
}

func (info *ClientInfo) IsTournamentClient() bool {
	return info.Version.Stream == "tourney"
}

func NewClientInfo(input string) (*ClientInfo, error) {
	args := strings.Split(input, "|")

	if len(args) < 2 {
		return nil, fmt.Errorf("invalid client data: %s", input)
	}

	/* Sent in every client version */
	clientVersionString := args[0]
	timezoneOffsetString := args[1]

	timezoneOffset, err := strconv.Atoi(timezoneOffsetString)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone offset '%s': %q", timezoneOffsetString, err)
	}

	clientVersion, err := NewClientVersion(clientVersionString)
	if err != nil {
		return nil, fmt.Errorf("invalid client version '%s': %q", clientVersionString, err)
	}

	/* Not sent in every client version */
	displayCity := false
	clientHashString := GenericClientHash
	friendOnlyDMs := new(bool)
	customProtocolVersion := 0

	if len(args) > 2 {
		displayCity = args[2] == "1"
	}
	if len(args) > 3 {
		clientHashString = args[3]
	}
	if len(args) > 4 {
		friendOnlyDMs = new(args[4] == "1")
	}
	if len(args) > 5 {
		// Modded clients can specify a custom protocol
		// version to make use of newer features.
		// This is not a feature on the official clients.
		customProtocolVersion, _ = strconv.Atoi(args[5])
	}

	clientHash, err := NewClientHash(clientHashString)
	if err != nil {
		return nil, fmt.Errorf("invalid client hash: '%s': %q", clientHashString, err)
	}

	return &ClientInfo{
		Version:         *clientVersion,
		Identifier:      *clientHash,
		Timezone:        timezoneOffset,
		FriendOnlyDMs:   friendOnlyDMs,
		DisplayCity:     displayCity,
		ProtocolVersion: customProtocolVersion,
	}, nil
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}
