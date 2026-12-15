package event

import (
	"gowa/internal/command"
	"strings"
)

type ParsedCommandInput struct {
	Trigger    string
	Args       []string
	RawArgs    string
	IsShortcut bool
	Kind       string
	OK         bool
}

func ParseCommandInput(rawText, prefix string, isOwner bool) (trigger string, args []string, rawArgs string, isShortcut bool, ok bool) {
	return ParseCommandInputWithOptions(rawText, prefix, isOwner, false)
}

func ParseCommandInputWithOptions(rawText, prefix string, isOwner, isSubBot bool) (trigger string, args []string, rawArgs string, isShortcut bool, ok bool) {
	parsed := ParseCommandInputDetailed(rawText, prefix, isOwner, isSubBot)
	return parsed.Trigger, parsed.Args, parsed.RawArgs, parsed.IsShortcut, parsed.OK
}

func ParseCommandInputDetailed(rawText, prefix string, isOwner, isSubBot bool) ParsedCommandInput {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" {
		return ParsedCommandInput{}
	}

	if isOwner && !isSubBot && strings.HasPrefix(trimmed, "$") {
		cleanText := strings.TrimSpace(trimmed[1:])
		return ParsedCommandInput{
			Trigger:    "$",
			Args:       strings.Fields(cleanText),
			RawArgs:    cleanText,
			IsShortcut: true,
			Kind:       "shell",
			OK:         true,
		}
	}

	prefixLen := len(prefix)
	hasPrefix := false
	cleanText := trimmed

	if prefixLen > 0 && strings.HasPrefix(trimmed, prefix) {
		hasPrefix = true
		cleanText = strings.TrimSpace(trimmed[prefixLen:])
	}

	if cleanText == "" {
		return ParsedCommandInput{}
	}

	parts := strings.Fields(cleanText)
	if len(parts) == 0 {
		return ParsedCommandInput{}
	}

	potentialTrigger := strings.ToLower(parts[0])

	if hasPrefix {
		return ParsedCommandInput{
			Trigger: potentialTrigger,
			Args:    parts[1:],
			RawArgs: strings.TrimSpace(cleanText[len(parts[0]):]),
			Kind:    "prefix",
			OK:      true,
		}
	}

	if isOwner {

		if _, exists := command.Find(potentialTrigger); exists {
			return ParsedCommandInput{
				Trigger:    potentialTrigger,
				Args:       parts[1:],
				RawArgs:    strings.TrimSpace(cleanText[len(parts[0]):]),
				IsShortcut: true,
				Kind:       "shortcut",
				OK:         true,
			}
		}

	}

	return ParsedCommandInput{}
}
