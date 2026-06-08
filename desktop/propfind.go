package main

import (
	"encoding/xml"
	"io"
	"path"
	"strings"
	"time"
)

// davResponse mirrors the subset of WebDAV PROPFIND XML we care about.
type davMultistatus struct {
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href     string       `xml:"href"`
	Propstat []davPropstat `xml:"propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"prop"`
	Status string  `xml:"status"`
}

type davProp struct {
	DisplayName      string `xml:"displayname"`
	ResourceType     davResourceType `xml:"resourcetype"`
	ContentLength    int64  `xml:"getcontentlength"`
	LastModified     string `xml:"getlastmodified"`
}

type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}

// parsePropfind decodes a WebDAV 207 Multi-Status body into FileEntry values.
// The first response entry is the directory itself; we skip it.
func parsePropfind(r io.Reader) ([]FileEntry, error) {
	var ms davMultistatus
	if err := xml.NewDecoder(r).Decode(&ms); err != nil {
		return nil, err
	}

	out := make([]FileEntry, 0, len(ms.Responses))
	for i, res := range ms.Responses {
		if i == 0 {
			continue // skip the collection entry itself
		}
		// Only include propstats with 200 OK.
		for _, ps := range res.Propstat {
			if !strings.Contains(ps.Status, "200") {
				continue
			}
			isDir := ps.Prop.ResourceType.Collection != nil
			name := path.Base(strings.TrimSuffix(res.Href, "/"))
			mod := ""
			if t, err := time.Parse(time.RFC1123, ps.Prop.LastModified); err == nil {
				mod = t.Format(time.RFC3339)
			}
			out = append(out, FileEntry{
				Name:  name,
				IsDir: isDir,
				Size:  ps.Prop.ContentLength,
				Mod:   mod,
			})
		}
	}
	return out, nil
}

