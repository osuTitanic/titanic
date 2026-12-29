package osu

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Lekuruu/chio-go"
	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/osuTitanic/titanic/internal/discord"
	"github.com/osuTitanic/titanic/internal/email"
	"github.com/osuTitanic/titanic/internal/permissions"
	"github.com/osuTitanic/titanic/internal/schemas"
)

func (client *OsuClient) ValidateHardware(user *schemas.User, perms *permissions.Set) bool {
	if !client.Info.SupportsClientHash() {
		// Client does not support HWIDs
		return true
	}

	app := client.app.State
	device := client.Info.Identifier

	matches, err := app.Clients.ManyByHardware(
		device.AdaptersChecksum,
		device.RegistryKeyChecksum,
		device.DiskSignatureChecksum,
		"User",
	)
	if err != nil {
		client.Logger.Warn("Failed to check hardware matches", "error", err)
		return true // assume it's valid
	}

	var hasOwnMatch bool
	var hasExactMatch bool
	var otherMatches []*schemas.HardwareInfo // matches from other users

	// we encourage users to use their oldest account and won't scream
	// at them if they got hwid matches if they use that account
	oldestUserId := user.Id

	for _, match := range matches {
		if match.UserId == user.Id {
			hasOwnMatch = true

			// If we got an exact match, this device is already known
			if matchesHash(match.Adapters, device.AdaptersChecksum, false) &&
				matchesHash(match.UniqueId, device.RegistryKeyChecksum, false) &&
				matchesHash(match.DiskSignature, device.DiskSignatureChecksum, false) {
				hasExactMatch = true
			}
			continue
		}

		otherMatches = append(otherMatches, match)
		oldestUserId = min(oldestUserId, match.UserId)
	}

	var newDevice bool
	if !hasExactMatch {
		// User logged in from a new device!
		client.Logger.Info(
			"New hardware detected",
			"adapters", device.AdaptersChecksum,
			"registryKey", device.RegistryKeyChecksum,
			"diskSignature", device.DiskSignatureChecksum,
		)
		newDevice, err = app.Clients.Ensure(&schemas.HardwareInfo{
			UserId:        user.Id,
			Executable:    device.ExecutableChecksum,
			Adapters:      device.AdaptersChecksum,
			UniqueId:      device.RegistryKeyChecksum,
			DiskSignature: device.DiskSignatureChecksum,
		})
		if err != nil {
			client.Logger.Warn("Failed to store client hardware info", "error", err)
		}
	}

	// Some users can bypass multiaccounting checks
	// or it may be disabled in the config entirely
	canBypass := app.Config.AllowMultiaccounting ||
		user.IsBot ||
		perms.IsAdmin() ||
		perms.InGroup(constants.GroupBypass) ||
		perms.Has("bancho.multiaccounting.bypass")

	// or the user is using their oldest account, which is fine
	usingOldestAccount := user.Id <= oldestUserId

	if !canBypass && !usingOldestAccount {
		adaptersVerified, uniqueIdVerified, diskVerified, err := app.Clients.VerifiedFor(
			device.AdaptersChecksum,
			device.RegistryKeyChecksum,
			device.DiskSignatureChecksum,
		)
		if err != nil {
			client.Logger.Warn("Failed to check verified hardware hashes", "error", err)
			return true
		}

		// User tries to log into an account with banned hardware matches
		// Check if the user is eligable to be autobanned
		// A matching disk signature could be a false-positive here, so
		// we only check adapters and registry keys

		autoRestrict := shouldAutobanHardware(
			device,
			otherMatches,
			adaptersVerified,
			uniqueIdVerified,
		)

		if autoRestrict {
			client.Logger.Warn("Auto-restricting user for multiaccounting")

			if err := client.Restrict(app, "Multiaccounting", nil, true); err != nil {
				client.Logger.Error("Failed to auto-restrict user for multiaccounting", "error", err)
				client.DeliverError(chio.ServerError)
				return false
			}

			// buh bye, have fun with support tickets
			client.DeliverError(chio.UserBanned)
			return false
		}

		// User was found to be multiaccounting (potentially)

		// We don't want to spam staff logs with multiaccounting
		// so I added a 6 hour cooldown for notifications

		if !client.hasNotificationCooldown(user.Id) {
			// Notify staff through officer
			embed := buildMultiaccountingEmbed(
				app.Config.OsuBaseUrl(),
				user,
				device,
				otherMatches,
				adaptersVerified,
				uniqueIdVerified,
				diskVerified,
			)
			client.notifyOfficer(embed)

			const userNotice = "We have found that you are using multiple accounts on this server. " +
				"Please note that multiaccounting is not allowed, and will result in a ban. " +
				"If you believe this is a mistake, please contact an admin for further assistance!"

			// Notify user as well
			client.app.Bot.ToUser(userNotice, client.Name())
		}
	}

	sendNewLocationEmail := newDevice &&
		// no new match was detected
		!hasOwnMatch &&
		// beep boop, what is multiaccounting?
		!user.IsBot &&
		// if its the first time logging in, of course we're going to have new hwids
		hasPlaycount(user) &&
		// this client only sends adapters, which are a bit unreliable
		client.Info.SupportsUniqueIDs()

	if sendNewLocationEmail {
		client.sendNewLocationEmail(user)
	}

	return true
}

func (client *OsuClient) hasNotificationCooldown(userId int) bool {
	key := fmt.Sprintf("multiaccounting:%d", userId)
	hasCooldown, err := client.app.State.Redis.SetNX(context.Background(), key, 1, 6*time.Hour).Result()

	if err != nil {
		client.Logger.Warn("Failed to check multiaccounting cooldown", "error", err)
		return true
	}

	return !hasCooldown
}

func shouldAutobanHardware(
	hash ClientHash,
	matches []*schemas.HardwareInfo,
	adaptersVerified,
	uniqueIdVerified bool,
) bool {
	for _, match := range matches {
		if !match.Banned {
			continue
		}

		if matchesHash(match.Adapters, hash.AdaptersChecksum, adaptersVerified) ||
			matchesHash(match.UniqueId, hash.RegistryKeyChecksum, uniqueIdVerified) {
			return true
		}
	}

	return false
}

func buildMultiaccountingEmbed(
	baseUrl string,
	user *schemas.User,
	hash ClientHash,
	otherMatches []*schemas.HardwareInfo,
	adaptersVerified, uniqueIdVerified, diskVerified bool,
) discord.Embed {
	baseUrl = strings.TrimRight(baseUrl, "/")
	userLink := fmt.Sprintf("[%s](%s/u/%d)", user.Name, baseUrl, user.Id)

	title := "Potential multiaccounting detected"
	description := fmt.Sprintf("%s logged in with hardware matching other account(s).", userLink)
	color := 0xF2A900

	names := make(map[int]string) // names from other accounts

	adapterMatches := 0
	uniqueIdMatches := 0
	diskMatches := 0

	for _, match := range otherMatches {
		if _, ok := names[match.UserId]; !ok {
			names[match.UserId] = ""
		}
		if names[match.UserId] == "" && match.User != nil {
			names[match.UserId] = match.User.Name
		}

		if matchesHash(match.Adapters, hash.AdaptersChecksum, adaptersVerified) {
			adapterMatches++
		}
		if matchesHash(match.UniqueId, hash.RegistryKeyChecksum, uniqueIdVerified) {
			uniqueIdMatches++
		}
		if matchesHash(match.DiskSignature, hash.DiskSignatureChecksum, diskVerified) {
			diskMatches++
		}
	}

	userIds := make([]int, 0, len(names))
	for id := range names {
		userIds = append(userIds, id)
	}
	slices.Sort(userIds) // oldest user id should appear first

	var accounts strings.Builder
	for i, id := range userIds {
		if i >= 10 {
			fmt.Fprintf(&accounts, "\n... and %d more", len(userIds)-i)
			break
		}

		line := fmt.Sprintf("- [Unknown #%d](%s/u/%d)", id, baseUrl, id)
		if name := names[id]; name != "" {
			line = fmt.Sprintf("- [%s](%s/u/%d) (`#%d`)", name, baseUrl, id, id)
		}
		if accounts.Len() > 0 {
			accounts.WriteByte('\n')
		}
		accounts.WriteString(line)
	}

	embed := discord.Embed{
		Title:       new(title),
		Description: new(description),
		Color:       new(color),
		Timestamp:   new(time.Now().UTC()),
	}
	embed.AddField("User ID", fmt.Sprintf("`%d`", user.Id), true)
	embed.AddField("Matched Accounts", accounts.String(), false)

	if !adaptersVerified {
		embed.AddField("Adapters", fmt.Sprintf("`%s` (%d matching)", hash.AdaptersChecksum, adapterMatches), false)
	}
	if !uniqueIdVerified {
		embed.AddField("Registry Key", fmt.Sprintf("`%s` (%d matching)", hash.RegistryKeyChecksum, uniqueIdMatches), false)
	}
	if !diskVerified {
		embed.AddField("Disk Drive Signature", fmt.Sprintf("`%s` (%d matching)", hash.DiskSignatureChecksum, diskMatches), false)
	}
	return embed
}

func (client *OsuClient) sendNewLocationEmail(user *schemas.User) {
	mailer := client.app.State.Email
	logger := client.Logger

	baseUrl := strings.TrimRight(client.app.State.Config.OsuBaseUrl(), "/")
	country := constants.GetCountryNameFromCode(client.Country())
	if country == "" {
		country = "Unknown"
	}

	msg := &email.Message{
		To:       []string{user.Email},
		Subject:  constants.EmailNewLocationSubject,
		TextBody: fmt.Sprintf(constants.EmailNewLocation, user.Name, country, baseUrl, baseUrl),
	}

	go func() {
		if err := mailer.Send(msg); err != nil {
			logger.Warn("Failed to send new location email", "error", err)
		}
	}()
}

func (client *OsuClient) notifyOfficer(embed discord.Embed) {
	officer := client.app.State.Officer
	logger := client.Logger

	go func() {
		if err := officer.Call(discord.OfficerTagModeration, "", embed); err != nil {
			logger.Warn("Failed to send officer notification", "error", err)
		}
	}()
}

func hasPlaycount(user *schemas.User) bool {
	for _, s := range user.Stats {
		if s != nil && s.Playcount > 0 {
			return true
		}
	}
	return false
}

func matchesHash(stored, current string, verified bool) bool {
	return !verified && strings.EqualFold(stored, current)
}
