package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"khmer-font/internal/web"
)

var version = "dev" // set by tools/release.sh

// downloads is where new versions are published.
const downloads = "https://github.com/MuyleangIng/khmer-font/releases/latest/download"

// fetch downloads a file. progress, when given, hears how much has arrived.
func fetch(address string, limit int64, progress func(done, total int64)) ([]byte, error) {
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, err
	}
	res, err := web.Get(req)
	if err != nil {
		return nil, errors.New("cannot reach the download page, check your internet connection")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errors.New("no published version found yet")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the download page answered %s", res.Status)
	}
	var data bytes.Buffer
	from := io.LimitReader(res.Body, limit+1)
	for {
		n, err := io.CopyN(&data, from, 64<<10)
		if progress != nil && n > 0 {
			progress(int64(data.Len()), res.ContentLength)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("the download stopped, please try again")
		}
	}
	if int64(data.Len()) > limit {
		return nil, errors.New("the download is too large")
	}
	return data.Bytes(), nil
}

// newer reports whether version a is newer than b. A version that is not a number, such as
// a test build, counts as old.
func newer(a, b string) bool {
	parse := func(v string) (n [3]int, ok bool) {
		count, _ := fmt.Sscanf(v, "%d.%d.%d", &n[0], &n[1], &n[2])
		return n, count == 3
	}
	x, okA := parse(a)
	y, okB := parse(b)
	if !okA || !okB {
		return okA
	}
	return slices.Compare(x[:], y[:]) > 0
}

func programFile() string {
	name := "khmer-font-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// readRelease reads checksums.txt: a "version X" line, then "sha256  file" lines.
func readRelease(text []byte, file string) (latest, sum string) {
	lines := bufio.NewScanner(bytes.NewReader(text))
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) != 2 {
			continue
		}
		if f[0] == "version" {
			latest = f[1]
		} else if f[1] == file {
			sum = f[0]
		}
	}
	return
}

// update replaces the program with the newest version after checking its checksum.
func (a *app) update() error {
	from := downloads
	if other := os.Getenv("KHMER_FONT_DOWNLOADS"); other != "" { // for testing a release
		u, err := url.Parse(other)
		if err != nil || u.Scheme != "https" && u.Hostname() != "127.0.0.1" {
			return errors.New("KHMER_FONT_DOWNLOADS must start with https://")
		}
		from = other
	}
	fmt.Printf("\n%s\n\n", paint("1", "Updating khmer-font"))
	var latest, sum string
	err := working("Looking for a new version", func() error {
		list, err := fetch(from+"/checksums.txt", 1<<20, nil)
		if err != nil {
			return err
		}
		latest, sum = readRelease(list, programFile())
		if latest == "" || sum == "" {
			return fmt.Errorf("the newest version has no file for %s %s", runtime.GOOS, runtime.GOARCH)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !newer(latest, version) {
		done("You have the newest version, " + version)
		fmt.Println()
		return nil
	}
	fmt.Printf("  You have %s, the newest is %s\n", version, paint("1;36", latest))
	var packed, data []byte
	err = loading("Downloading "+latest, func(progress func(done, total int64)) (err error) {
		packed, err = fetch(from+"/"+programFile()+".gz", 200<<20, progress)
		return err
	})
	if err != nil {
		return err
	}
	err = working("Checking that the download is complete and safe", func() error {
		if z, err := gzip.NewReader(bytes.NewReader(packed)); err == nil {
			data, _ = io.ReadAll(io.LimitReader(z, 400<<20))
		}
		if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
			return errors.New("the download is damaged, nothing was changed")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.path("bin"), 0o755); err != nil {
		return err
	}
	if err := replaceProgram(a.program(), data); err != nil {
		return err
	}
	next := exec.Command(a.program(), "setup", "--updated")
	next.Stdin, next.Stdout, next.Stderr = os.Stdin, os.Stdout, os.Stderr
	return next.Run()
}
