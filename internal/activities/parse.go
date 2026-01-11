package activities

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type ParseInput struct {
	URL  string `json:"url"`
	Body []byte `json:"body"`
}

type ParseOutput struct {
	Title string   `json:"title"`
	Links []string `json:"links"`
}

// Parse extracts Title and Links from the HTML.
func (a *Activities) Parse(ctx context.Context, input ParseInput) (*ParseOutput, error) {
	doc, err := html.Parse(bytes.NewReader(input.Body))
	if err != nil {
		return nil, fmt.Errorf("failed to parse html: %w", err)
	}

	base, err := url.Parse(input.URL)
	if err != nil {
		return nil, fmt.Errorf("invalid base url: %w", err)
	}

	output := &ParseOutput{
		Links: []string{},
	}

	var f func(*html.Node)
	f = func(n *html.Node) {
		// Extract Title
		if n.Type == html.ElementNode && n.Data == "title" {
			if n.FirstChild != nil {
				output.Title = n.FirstChild.Data
			}
		}

		// Extract Links
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					cleanLink := strings.TrimSpace(attr.Val)
					if cleanLink == "" {
						continue
					}

					// Resolve relative paths
					linkURL, err := url.Parse(cleanLink)
					if err == nil {
						resolved := base.ResolveReference(linkURL)

						// Normalize hosts (strip www.)
						baseHost := strings.TrimPrefix(base.Host, "www.")
						linkHost := strings.TrimPrefix(resolved.Host, "www.")

						if baseHost == linkHost {
							output.Links = append(output.Links, resolved.String())
						} else {
							fmt.Printf("Skipping external link: %s\n", resolved.String())
						}
					}
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)

	return output, nil
}
