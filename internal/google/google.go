// Package google finds and downloads Khmer fonts from Google Fonts.
package google

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const (
	listURL = "https://fonts.google.com/metadata/fonts"
	cssURL  = "https://fonts.googleapis.com/css2?family="
)

var client = &http.Client{Timeout: 60 * time.Second}

func get(address string, limit int64) ([]byte, error) {
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "khmer-font") // Google answers unknown programs with plain TTF files
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("cannot reach Google Fonts, check your internet connection")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Fonts answered %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("the answer from Google Fonts is too large")
	}
	return data, err
}

// List returns the names of all font families that support Khmer.
func List() ([]string, error) {
	data, err := get(listURL, 64<<20)
	if err != nil {
		return nil, err
	}
	if i := bytes.IndexByte(data, '{'); i > 0 {
		data = data[i:]
	}
	var answer struct {
		FamilyMetadataList []struct {
			Family  string
			Subsets []string
		}
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, errors.New("Google Fonts changed its font list")
	}
	var names []string
	for _, f := range answer.FamilyMetadataList {
		if slices.Contains(f.Subsets, "khmer") {
			names = append(names, f.Family)
		}
	}
	return names, nil
}

var face = regexp.MustCompile(`(?s)font-style: normal;.*?font-weight: (\d+);.*?url\((https://fonts\.gstatic\.com/[^)\s]+\.(?:ttf|otf))\)`)

// Download returns the regular and bold files of a family. They are the same file when
// the family has only one weight.
func Download(family string) (regular, bold []byte, err error) {
	name := url.QueryEscape(family)
	css, err := get(cssURL+name+":wght@400;700", 1<<20)
	if err != nil {
		if css, err = get(cssURL+name, 1<<20); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", family, err)
		}
	}
	links := map[int]string{}
	for _, m := range face.FindAllSubmatch(css, -1) {
		weight, _ := strconv.Atoi(string(m[1]))
		links[weight] = string(m[2])
	}
	if links[400] == "" {
		return nil, nil, fmt.Errorf("Google Fonts has no regular file for %s", family)
	}
	if regular, err = get(links[400], 32<<20); err != nil {
		return nil, nil, err
	}
	bold = regular
	if links[700] != "" {
		bold, err = get(links[700], 32<<20)
	}
	return regular, bold, err
}
