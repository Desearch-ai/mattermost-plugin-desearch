package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	trigger       = "desearch"
	maxQueryRunes = 500
)

type Plugin struct {
	plugin.MattermostPlugin
}

func (p *Plugin) OnActivate() error {
	return p.API.RegisterCommand(&model.Command{
		Trigger:          trigger,
		AutoComplete:     true,
		AutoCompleteDesc: "Search the web privately with Desearch. Uses API credits.",
		AutoCompleteHint: "<query>",
	})
}

func (p *Plugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	reply := func(text string) (*model.CommandResponse, *model.AppError) {
		return &model.CommandResponse{
			ResponseType: model.CommandResponseTypeEphemeral, Text: text, SkipSlackParsing: true,
		}, nil
	}
	command := strings.TrimSpace(args.Command)
	name, query := command, ""
	if end := strings.IndexFunc(command, unicode.IsSpace); end >= 0 {
		name, query = command[:end], strings.TrimSpace(command[end:])
	}
	if !strings.EqualFold(name, "/"+trigger) || query == "" {
		return reply("Enter a web search query. Usage: `/desearch <query>`.")
	}
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > maxQueryRunes {
		return reply("Enter a valid search query of 500 characters or fewer.")
	}

	var config configuration
	if err := p.API.LoadPluginConfiguration(&config); err != nil {
		return reply("Desearch settings could not be loaded. Contact your Mattermost administrator.")
	}
	if !model.IsValidId(args.ChannelId) || !config.allows(args.ChannelId) ||
		!p.API.HasPermissionToChannel(args.UserId, args.ChannelId, model.PermissionCreatePost) {
		return reply("Desearch is disabled in this channel. Contact your Mattermost administrator for access.")
	}
	key := readCredential()
	if key == "" {
		return reply("Desearch needs an API key. Contact your Mattermost administrator.")
	}
	results, err := search(key, query)
	if err != nil {
		return reply(searchErrorMessage(err))
	}
	return reply(formatResults(results, key))
}

func searchErrorMessage(err error) string {
	switch err {
	case errUnauthorized:
		return "Desearch rejected the API key. Contact your Mattermost administrator."
	case errCredits:
		return "Desearch credits are unavailable. Contact your Mattermost administrator."
	case errThrottled:
		return "Desearch is rate limited. Try again shortly."
	case errTimeout:
		return "Desearch timed out. Try a more specific query or try again later."
	case errMalformed:
		return "Desearch returned an unreadable response. Try again later."
	default:
		return "Desearch is temporarily unavailable. Try again later."
	}
}
