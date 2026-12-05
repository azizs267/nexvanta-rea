//go:build windows

package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"time"
)

// Fixed local read-only HKLM query. Never read uninstall commands or user hives.
// Explicit registry views; DoNotExpandEnvironmentNames prevents expansion of paths.
const softwareQuery = `$ErrorActionPreference='Stop'; [Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false); $views=@([Microsoft.Win32.RegistryView]::Registry32); if([Environment]::Is64BitOperatingSystem){$views+= [Microsoft.Win32.RegistryView]::Registry64}; $rows=New-Object 'System.Collections.Generic.List[object]'; foreach($view in $views){$base=[Microsoft.Win32.RegistryKey]::OpenBaseKey([Microsoft.Win32.RegistryHive]::LocalMachine,$view); try{$key=$base.OpenSubKey('SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall',$false); if($null -eq $key){continue}; try{foreach($name in $key.GetSubKeyNames()){if($rows.Count -ge 1001){break}; $entry=$key.OpenSubKey($name,$false); if($null -eq $entry){$rows.Add([pscustomobject]@{DisplayName=$null;Publisher=$null;DisplayVersion=$null});continue}; try{$opt=[Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames; $n=$entry.GetValue('DisplayName',$null,$opt); $p=$entry.GetValue('Publisher',$null,$opt); $v=$entry.GetValue('DisplayVersion',$null,$opt); if($n -isnot [string]){$n=$null}; if($p -isnot [string]){$p=$null}; if($v -isnot [string]){$v=$null}; if($n.Length -gt 80){$n=$null}; if($p.Length -gt 80){$p=$null}; if($v.Length -gt 40){$v=$null}; $rows.Add([pscustomobject]@{DisplayName=$n;Publisher=$p;DisplayVersion=$v})}finally{$entry.Dispose()}}}finally{$key.Dispose()}}finally{$base.Dispose()}}; Microsoft.PowerShell.Utility\ConvertTo-Json -InputObject @($rows.ToArray()) -Compress`

func collectSoftware() (SoftwareSnapshot, error) {
	var out SoftwareSnapshot
	dir, e := systemDirectory()
	if e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", softwareQuery)
	var b cappedOutput
	cmd.Stdout = &b
	if cmd.Run() != nil {
		return out, errors.New("local software registry query failed")
	}
	out.Software, out.Complete, e = parseSoftwareRows(b.buf.Bytes())
	if e != nil {
		return SoftwareSnapshot{}, e
	}
	out.CollectedAt = time.Now().UTC()
	return out, nil
}
