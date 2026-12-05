//go:build windows

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"time"
)

// Fixed local read-only query, no user-supplied command, paths or device identifiers.
const driverQuery = `$ErrorActionPreference='Stop'; [Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false); $r=@(CimCmdlets\Get-CimInstance -ClassName Win32_PnPSignedDriver -Property InfName,DriverVersion | Microsoft.PowerShell.Utility\Select-Object -First 1001 -Property InfName,DriverVersion); Microsoft.PowerShell.Utility\ConvertTo-Json -InputObject $r -Compress`

func collectDrivers() (DriverSnapshot, error) {
	var out DriverSnapshot
	dir, e := systemDirectory()
	if e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", driverQuery)
	var b cappedOutput
	cmd.Stdout = &b
	if cmd.Run() != nil {
		return out, errors.New("local PnP driver query failed")
	}
	out.Drivers, out.Complete, e = parseDriverRows(b.buf.Bytes())
	if e != nil {
		return DriverSnapshot{}, e
	}
	out.CollectedAt = time.Now().UTC()
	return out, nil
}
