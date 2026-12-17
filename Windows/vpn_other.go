//go:build !windows

package main

import (
	"context"
	"net"
)

func physicalAdapters(context.Context) []net.Interface { return nil }
