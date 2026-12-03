package main

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const (
	maxResults        = 5
	maxLinkBytes      = 500
	maxTitleRunes     = 120
	maxHighlightRunes = 200
)

func formatResults(results []searchResult, key string) string {
	var message strings.Builder
	rank := 0
	for _, result := range results {
		href := webLink(result.URL, key)
		if href == "" {
			continue
		}
		title := ""
		if !strings.Contains(result.Title, key) {
			title = literalText(result.Title, maxTitleRunes)
		}
		if title == "" {
			title = "Open source"
		}
		rank++
		if rank == 1 {
			message.WriteString("**Desearch web results**")
		}
		fmt.Fprintf(&message, "\n\n%d. [%s](<%s>)", rank, title, href)

		for _, highlight := range result.Highlights {
			if strings.Contains(highlight, key) {
				continue
			}
			if excerpt := literalText(highlight, maxHighlightRunes); excerpt != "" {
				fmt.Fprintf(&message, "  \n   %s", excerpt)
				break
			}
		}
		if rank == maxResults {
			break
		}
	}
	if rank == 0 {
		return "Desearch found no web results with usable source links."
	}
	return message.String()
}

func webLink(raw, key string) string {
	if len(raw) > maxLinkBytes || strings.Contains(raw, key) ||
		strings.ContainsAny(raw, "<>\\\"`") ||
		strings.ContainsFunc(raw, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
		}) {
		return ""
	}
	link, err := url.Parse(raw)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Hostname() == "" || link.User != nil {
		return ""
	}
	host := link.Hostname()
	if net.ParseIP(host) == nil && !strings.Contains(host, ".") {
		return ""
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil || strings.Contains(decoded, key) {
		return ""
	}
	encoded := strings.ReplaceAll(link.String(), "&", "&amp;")
	if len(encoded) > maxLinkBytes {
		return ""
	}
	return encoded
}

// Encode punctuation so highlights and titles cannot add Markdown, links, or mentions.
func literalText(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	var escaped strings.Builder
	count := 0
	for _, r := range text {
		if count == limit {
			escaped.WriteString("…")
			break
		}
		if r >= '!' && r <= '~' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			escaped.WriteString("&#")
			escaped.WriteString(strconv.Itoa(int(r)))
			escaped.WriteByte(';')
		} else {
			escaped.WriteRune(r)
		}
		count++
	}
	return escaped.String()
}
