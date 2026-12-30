//go:build !windows

package mount

import (
	"fmt"
	"strings"
)

type flagOp uint8

const (
	setFlag flagOp = iota
	clearFlag
	setPropagation
)

var flags = map[string]struct {
	op   flagOp
	flag int
}{
	"defaults":      {setFlag, 0},
	"ro":            {setFlag, RDONLY},
	"rw":            {clearFlag, RDONLY},
	"suid":          {clearFlag, NOSUID},
	"nosuid":        {setFlag, NOSUID},
	"dev":           {clearFlag, NODEV},
	"nodev":         {setFlag, NODEV},
	"exec":          {clearFlag, NOEXEC},
	"noexec":        {setFlag, NOEXEC},
	"sync":          {setFlag, SYNCHRONOUS},
	"async":         {clearFlag, SYNCHRONOUS},
	"dirsync":       {setFlag, DIRSYNC},
	"remount":       {setFlag, REMOUNT},
	"mand":          {setFlag, MANDLOCK},
	"nomand":        {clearFlag, MANDLOCK},
	"atime":         {clearFlag, NOATIME},
	"noatime":       {setFlag, NOATIME},
	"diratime":      {clearFlag, NODIRATIME},
	"nodiratime":    {setFlag, NODIRATIME},
	"bind":          {setFlag, BIND},
	"rbind":         {setFlag, RBIND},
	"unbindable":    {setPropagation, UNBINDABLE},
	"runbindable":   {setPropagation, RUNBINDABLE},
	"private":       {setPropagation, PRIVATE},
	"rprivate":      {setPropagation, RPRIVATE},
	"shared":        {setPropagation, SHARED},
	"rshared":       {setPropagation, RSHARED},
	"slave":         {setPropagation, SLAVE},
	"rslave":        {setPropagation, RSLAVE},
	"relatime":      {setFlag, RELATIME},
	"norelatime":    {clearFlag, RELATIME},
	"strictatime":   {setFlag, STRICTATIME},
	"nostrictatime": {clearFlag, STRICTATIME},
}

var validFlags = map[string]bool{
	"":          true,
	"size":      true,
	"mode":      true,
	"uid":       true,
	"gid":       true,
	"nr_inodes": true,
	"nr_blocks": true,
	"mpol":      true,
}

var propagationFlags = map[string]bool{
	"bind":        true,
	"rbind":       true,
	"unbindable":  true,
	"runbindable": true,
	"private":     true,
	"rprivate":    true,
	"shared":      true,
	"rshared":     true,
	"slave":       true,
	"rslave":      true,
}

// MergeTmpfsOptions merge mount options to make sure there is no duplicate.
func MergeTmpfsOptions(options []string) ([]string, error) {
	// We use collisions maps to remove duplicates.
	// For flag, the key is the flag value (the key for propagation flag is -1)
	// For data=value, the key is the data
	flagCollisions := map[int]bool{}
	dataCollisions := map[string]bool{}

	var newOptions []string
	// We process in reverse order
	for i := len(options) - 1; i >= 0; i-- {
		option := options[i]
		if option == "defaults" {
			continue
		}
		if f, ok := flags[option]; ok && f.flag != 0 {
			// There is only one propagation mode
			key := f.flag
			if propagationFlags[option] {
				key = -1
			}
			// Check to see if there is collision for flag
			if !flagCollisions[key] {
				// We prepend the option and add to collision map
				newOptions = append([]string{option}, newOptions...)
				flagCollisions[key] = true
			}
			continue
		}
		opt, _, ok := strings.Cut(option, "=")
		if !ok || !validFlags[opt] {
			return nil, fmt.Errorf("invalid tmpfs option %q", opt)
		}
		if !dataCollisions[opt] {
			// We prepend the option and add to collision map
			newOptions = append([]string{option}, newOptions...)
			dataCollisions[opt] = true
		}
	}

	return newOptions, nil
}

// parseOptions parses fstab type mount options into mount() flags,
// propagation flags, and device specific data.
//
// Keep propagation flags separate because MS_REC in the initial mount
// call turns bind into rbind.
func parseOptions(options string) (flag, propFlag int, data string) {
	var dataOpts []string

	for _, o := range strings.Split(options, ",") {
		// If the option does not exist in the flags table or the flag
		// is not supported on the platform,
		// then it is a data value for a specific fs type
		f, exists := flags[o]
		if !exists || f.flag == 0 {
			dataOpts = append(dataOpts, o)
			continue
		}
		switch f.op {
		case setFlag:
			flag |= f.flag
		case clearFlag:
			flag &^= f.flag
		case setPropagation:
			propFlag |= f.flag
		}
	}
	return flag, propFlag, strings.Join(dataOpts, ",")
}
