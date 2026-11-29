package hostinfo

import "golang.org/x/sys/windows/registry"

func virtualization() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	m, _, _ := k.GetStringValue("SystemManufacturer")
	p, _, _ := k.GetStringValue("SystemProductName")
	return classify(m + " " + p)
}
