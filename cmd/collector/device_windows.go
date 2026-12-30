package main

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

func localDeviceDigest(_ context.Context) string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer key.Close()
	id, kind, err := key.GetStringValue("MachineGuid")
	if err != nil || kind != registry.SZ {
		return ""
	}
	return deviceDigest("windows", id)
}
