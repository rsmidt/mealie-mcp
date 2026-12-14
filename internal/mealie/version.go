package mealie

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var MinVersion = Version{Major: 2, Minor: 8}

// Version is a Mealie release version. Builds that report a non-numeric version
// ("nightly", "develop") are treated as newer than any release.
type Version struct {
	Major, Minor int
	Dev          bool
	Raw          string
}

func ParseVersion(s string) Version {
	v := Version{Raw: s}
	parts := strings.SplitN(strings.TrimPrefix(s, "v"), ".", 3)
	if len(parts) < 2 {
		v.Dev = true
		return v
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		v.Dev = true
		return v
	}
	v.Major, v.Minor = major, minor
	return v
}

func (v Version) AtLeast(o Version) bool {
	if v.Dev {
		return true
	}
	return v.Major > o.Major || v.Major == o.Major && v.Minor >= o.Minor
}

func (v Version) String() string { return v.Raw }

type Status struct {
	Version Version
	User    User
}

var ErrAdminToken = errors.New("the Mealie API token belongs to an administrator; use a token of a dedicated non-admin user")

// Check verifies that Mealie is supported and that the token does not carry admin rights,
// which would let any authorized MCP client manage users and server settings.
func (c *Client) Check(ctx context.Context) (Status, error) {
	info, err := c.AppInfo(ctx)
	if err != nil {
		return Status{}, err
	}
	s := Status{Version: ParseVersion(info.Version)}
	if !s.Version.AtLeast(MinVersion) {
		return s, fmt.Errorf("mealie %s is not supported, %d.%d or later is required", info.Version, MinVersion.Major, MinVersion.Minor)
	}
	if s.User, err = c.Self(ctx); err != nil {
		return s, err
	}
	if s.User.Admin {
		return s, ErrAdminToken
	}
	return s, nil
}
