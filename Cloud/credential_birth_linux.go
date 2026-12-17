package main

import "golang.org/x/sys/unix"

func credentialBirth(path string) int64 {
	var st unix.Statx_t
	if unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_BTIME, &st) == nil && st.Mask&unix.STATX_BTIME != 0 {
		return st.Btime.Sec
	}
	return 0
}
