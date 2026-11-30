package types

import "strconv"

// Finding represents a detected secret or suspicious credential match.
type Finding struct {
	File    string
	Line    int
	Type    string
	Match   string
	Commit  string
	Message string

	IntroducedCommit   string
	RemovedCommit      string
	ExposureCommits    int
	ExposureWindow     string
	StillPresentInHEAD bool
}

// DedupKey returns a unique key for deduplicating findings by file, line, rule type, and match.
func (f Finding) DedupKey() string {
	return f.File + "\x00" + strconv.Itoa(f.Line) + "\x00" + f.Type + "\x00" + f.Match
}
