package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

var InvalidPattern = regexp.MustCompile(`[^a-zA-Z0-9_]`)

// MergeEnvVars combines the inherited environment with SSM-derived variables,
// letting Parameter Store win whenever a key is present in both.
//
// Precedence is expressed purely through ordering: os/exec de-duplicates
// cmd.Env before handing it to the child and keeps the last occurrence of each
// key, so ssmVars is appended second. Pass a nil environ to inherit nothing.
// The result is always non-nil, because a nil cmd.Env makes os/exec fall back
// to the parent's environment.
func MergeEnvVars(ssmVars []string, environ []string) []string {
	merged := make([]string, 0, len(environ)+len(ssmVars))
	merged = append(merged, environ...)
	merged = append(merged, ssmVars...)
	return merged
}

func BuildEnvVars(parameters map[string]string, sanitize bool, strip bool, upcase bool) []string {
	// Transform in sorted parameter order so collisions resolve deterministically.
	sources := make(map[string]string, len(parameters)) // final env key -> parameter name
	for _, name := range slices.Sorted(maps.Keys(parameters)) {
		key := name
		if sanitize {
			key = InvalidPattern.ReplaceAllString(key, "_")
		}
		if strip {
			key = InvalidPattern.ReplaceAllString(key, "")
		}
		if upcase {
			key = strings.ToUpper(key)
		}
		if prev, ok := sources[key]; ok {
			log.Warnf("Parameters %q and %q both map to %s; keeping the value of %q", prev, name, key, name)
		}
		sources[key] = name
	}

	vars := make([]string, 0, len(sources))
	for key, name := range sources {
		vars = append(vars, key+"="+parameters[name])
	}
	slices.Sort(vars)
	return vars
}

// checkReservedKeys rejects keys that change how the child loads code: PATH and LD_* (e.g. LD_PRELOAD).
// shortcut: denylist misses runtime loaders (BASH_ENV, PYTHONPATH, NODE_OPTIONS, JAVA_TOOL_OPTIONS...), upgrade to an allowlist flag if parameter writers are not trusted.
func checkReservedKeys(envVars []string) error {
	var reserved []string
	for _, v := range envVars {
		key, _, _ := strings.Cut(v, "=")
		if key == "PATH" || strings.HasPrefix(key, "LD_") {
			reserved = append(reserved, key)
		}
	}
	if len(reserved) > 0 {
		return fmt.Errorf("refusing to set reserved environment variables from Parameter Store: %s", strings.Join(reserved, ", "))
	}
	return nil
}
