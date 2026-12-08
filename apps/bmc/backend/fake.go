package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The fake BMC answers like a Supermicro X11 board (Redfish 1.x, with the
// web interface's console preview) with made-up data. It keeps power, boot,
// indicator and log state in memory, so actions can be tested end to end.
// It accepts ADMIN with the password "fakepass".

const (
	fakeUser = "ADMIN"
	fakePass = "fakepass"
)

type fakeBMC struct {
	mu     sync.Mutex
	power  string
	led    string
	boot   map[string]any
	sel    []map[string]any
	bmcLog []map[string]any
	etag   int
	resets []string
}

func newFakeBMC() *fakeBMC {
	f := &fakeBMC{power: "On", led: "Off", etag: 1,
		boot: map[string]any{"BootSourceOverrideEnabled": "Disabled", "BootSourceOverrideTarget": "None", "BootSourceOverrideMode": "UEFI",
			"BootSourceOverrideTarget@Redfish.AllowableValues": []string{"None", "Pxe", "Hdd", "Cd", "Usb", "BiosSetup", "UefiShell", "UefiHttp"}}}
	base := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	selMsgs := []struct{ sev, msg, sensor string }{
		{"OK", "Power Supply AC lost - Deasserted", "PS1 Status"},
		{"Warning", "Upper Critical - going high - Asserted, reading 86 C, threshold 85 C", "CPU1 Temp"},
		{"OK", "Upper Critical - going high - Deasserted", "CPU1 Temp"},
		{"Critical", "Lower Critical - going low - Asserted, reading 280 RPM", "FAN3"},
		{"OK", "Correctable ECC @ DIMMA1(CPU1) - Asserted", "Memory"},
		{"OK", "System Restart - Asserted", "OS Boot"},
	}
	for i := 0; i < 34; i++ {
		m := selMsgs[i%len(selMsgs)]
		f.sel = append(f.sel, map[string]any{"Id": fmt.Sprint(i + 1), "Name": "Log Entry " + fmt.Sprint(i+1), "EntryType": "SEL",
			"Severity": m.sev, "Message": m.msg, "SensorType": strings.Split(m.sensor, " ")[0], "SensorNumber": i % 9,
			"Created": base.Add(-time.Duration(34-i) * 97 * time.Minute).Format(time.RFC3339)})
	}
	for i, m := range []string{"Login from 192.0.2.42 via web", "Firmware image verified", "Session from 100.82.149.24 via Redfish", "Time synchronised with pool.ntp.org"} {
		f.bmcLog = append(f.bmcLog, map[string]any{"Id": fmt.Sprint(i + 1), "EntryType": "Oem", "Severity": "OK", "Message": m,
			"Created": base.Add(-time.Duration(4-i) * 3 * time.Hour).Format(time.RFC3339)})
	}
	return f
}

func link(p string) map[string]any { return map[string]any{"@odata.id": p} }

func coll(base string, ids ...string) map[string]any {
	var m []any
	for _, id := range ids {
		m = append(m, link(base+"/"+id))
	}
	return map[string]any{"@odata.id": base, "Members": m, "Members@odata.count": len(m)}
}

func ok() map[string]any   { return map[string]any{"State": "Enabled", "Health": "OK"} }
func warn() map[string]any { return map[string]any{"State": "Enabled", "Health": "Warning"} }

func (f *fakeBMC) resource(path string) (map[string]any, bool) {
	r := "/redfish/v1"
	on := f.power == "On"
	cpuTemp := 0
	if on {
		cpuTemp = 54
	}
	switch strings.TrimSuffix(path, "/") {
	case r:
		return map[string]any{"RedfishVersion": "1.8.0", "Name": "Root Service", "UUID": "00000000-0000-0000-0000-AC1F6B000001",
			"Vendor": "Supermicro", "Systems": link(r + "/Systems"), "Chassis": link(r + "/Chassis"), "Managers": link(r + "/Managers"),
			"AccountService": link(r + "/AccountService"), "SessionService": link(r + "/SessionService"), "UpdateService": link(r + "/UpdateService")}, true
	case r + "/Systems":
		return coll(r+"/Systems", "1"), true
	case r + "/Systems/1":
		boot := map[string]any{}
		for k, v := range f.boot {
			boot[k] = v
		}
		return map[string]any{"@odata.id": r + "/Systems/1", "@odata.etag": fmt.Sprintf("\"%d\"", f.etag), "Id": "1", "Name": "System",
			"Manufacturer": "Supermicro", "Model": "SYS-5019D-FN8TP", "SerialNumber": "A1234567890", "SKU": "To be filled by O.E.M.",
			"UUID": "00000000-0000-0000-0000-AC1F6B000001", "HostName": "lab-node-1", "BiosVersion": "1.4", "PowerState": f.power,
			"IndicatorLED": f.led, "Status": warn(), "Boot": boot,
			"ProcessorSummary": map[string]any{"Count": 1, "Model": "Intel(R) Xeon(R) D-2146NT CPU @ 2.30GHz", "Status": ok()},
			"MemorySummary":    map[string]any{"TotalSystemMemoryGiB": 128, "Status": ok()},
			"Processors":       link(r + "/Systems/1/Processors"), "Memory": link(r + "/Systems/1/Memory"),
			"Storage": link(r + "/Systems/1/Storage"), "EthernetInterfaces": link(r + "/Systems/1/EthernetInterfaces"),
			"LogServices": link(r + "/Systems/1/LogServices"),
			"Actions": map[string]any{"#ComputerSystem.Reset": map[string]any{"target": r + "/Systems/1/Actions/ComputerSystem.Reset",
				"ResetType@Redfish.AllowableValues": []string{"On", "ForceOff", "GracefulShutdown", "GracefulRestart", "ForceRestart", "Nmi", "ForceOn"}}}}, true
	case r + "/Systems/1/Processors":
		return coll(r+"/Systems/1/Processors", "1"), true
	case r + "/Systems/1/Processors/1":
		return map[string]any{"Id": "1", "Name": "Processor", "Socket": "CPU1", "Manufacturer": "Intel(R) Corporation",
			"Model": "Intel(R) Xeon(R) D-2146NT CPU @ 2.30GHz", "TotalCores": 8, "TotalThreads": 16, "MaxSpeedMHz": 4000,
			"ProcessorArchitecture": "x86", "InstructionSet": "x86-64", "Status": ok()}, true
	case r + "/Systems/1/Memory":
		return coll(r+"/Systems/1/Memory", "1", "2", "3", "4"), true
	case r + "/Systems/1/LogServices":
		return coll(r+"/Systems/1/LogServices", "Log1"), true
	case r + "/Systems/1/LogServices/Log1":
		return map[string]any{"Id": "Log1", "Name": "System Event Log", "MaxNumberOfRecords": 512, "OverWritePolicy": "WrapsWhenFull",
			"Entries": link(r + "/Systems/1/LogServices/Log1/Entries"),
			"Actions": map[string]any{"#LogService.ClearLog": map[string]any{"target": r + "/Systems/1/LogServices/Log1/Actions/LogService.ClearLog"}}}, true
	case r + "/Systems/1/LogServices/Log1/Entries":
		return entries(r+"/Systems/1/LogServices/Log1/Entries", f.sel), true
	case r + "/Systems/1/Storage":
		return coll(r+"/Systems/1/Storage", "HA-RAID"), true
	case r + "/Systems/1/Storage/HA-RAID":
		return map[string]any{"Id": "HA-RAID", "Name": "HA-RAID", "Status": ok(),
			"StorageControllers": []any{map[string]any{"Name": "Intel C620 SATA", "Model": "Lewisburg AHCI", "FirmwareVersion": "", "Status": ok()}},
			"Drives":             []any{link(r + "/Systems/1/Storage/HA-RAID/Drives/0"), link(r + "/Systems/1/Storage/HA-RAID/Drives/1"), link(r + "/Systems/1/Storage/HA-RAID/Drives/2")}}, true
	case r + "/Systems/1/EthernetInterfaces":
		return coll(r+"/Systems/1/EthernetInterfaces", "1", "2", "3", "4"), true
	case r + "/Chassis":
		return coll(r+"/Chassis", "1"), true
	case r + "/Chassis/1":
		return map[string]any{"Id": "1", "Name": "Computer System Chassis", "ChassisType": "RackMount", "Manufacturer": "Supermicro",
			"Model": "CSE-505-203B", "SerialNumber": "C5050LK00000000", "PartNumber": "CSE-505-203B", "IndicatorLED": f.led,
			"PowerState": f.power, "Status": warn(), "Thermal": link(r + "/Chassis/1/Thermal"), "Power": link(r + "/Chassis/1/Power"),
			"PCIeDevices":      link(r + "/Chassis/1/PCIeDevices"),
			"PhysicalSecurity": map[string]any{"IntrusionSensor": "Normal", "IntrusionSensorNumber": 170}}, true
	case r + "/Chassis/1/Thermal":
		t := func(name string, c, hi, crit int, h string) map[string]any {
			st := ok()
			st["Health"] = h
			if !on && name != "System Temp" && name != "Peripheral Temp" {
				return map[string]any{"Name": name, "Status": map[string]any{"State": "Absent"}}
			}
			return map[string]any{"Name": name, "ReadingCelsius": c, "UpperThresholdNonCritical": hi, "UpperThresholdCritical": crit, "UpperThresholdFatal": crit + 5, "Status": st}
		}
		fan := func(name string, rpm int, h string) map[string]any {
			st := ok()
			st["Health"] = h
			if !on {
				rpm = 0
			}
			return map[string]any{"Name": name, "Reading": rpm, "ReadingUnits": "RPM", "LowerThresholdCritical": 420, "LowerThresholdFatal": 280, "Status": st}
		}
		return map[string]any{"@odata.id": r + "/Chassis/1/Thermal",
			"Temperatures": []any{t("CPU Temp", cpuTemp, 85, 90, "OK"), t("PCH Temp", 48, 85, 90, "OK"), t("System Temp", 31, 80, 85, "OK"),
				t("Peripheral Temp", 38, 80, 85, "OK"), t("VRMCpu Temp", 45, 95, 100, "OK"), t("DIMMA1 Temp", 41, 80, 85, "OK"),
				t("DIMMB1 Temp", 42, 80, 85, "OK"), t("10G Temp", 61, 95, 100, "OK"), map[string]any{"Name": "M2NVMeSSD Temp", "Status": map[string]any{"State": "Absent"}}},
			"Fans": []any{fan("FAN1", 3400, "OK"), fan("FAN2", 3500, "OK"), fan("FAN3", 280, "Critical"), fan("FANA", 2100, "OK"),
				map[string]any{"Name": "FAN4", "Status": map[string]any{"State": "Absent"}}}}, true
	case r + "/Chassis/1/Power":
		watts := 0
		if on {
			watts = 74
		}
		v := func(name string, val, lo, hi float64) map[string]any {
			return map[string]any{"Name": name, "ReadingVolts": val, "LowerThresholdCritical": lo, "UpperThresholdCritical": hi, "Status": ok()}
		}
		return map[string]any{"@odata.id": r + "/Chassis/1/Power",
			"PowerControl": []any{map[string]any{"Name": "System Power Control", "PowerConsumedWatts": watts, "PowerCapacityWatts": 200,
				"PowerMetrics": map[string]any{"MinConsumedWatts": 61, "MaxConsumedWatts": 112, "AverageConsumedWatts": 76, "IntervalInMin": 60}}},
			"PowerSupplies": []any{map[string]any{"Name": "PS1", "Model": "PWS-203-1H", "SerialNumber": "P2030000001", "PowerCapacityWatts": 200,
				"LineInputVoltage": 231, "LastPowerOutputWatts": watts, "FirmwareVersion": "1.0", "Status": ok()}},
			"Voltages": []any{v("12V", 12.1, 10.7, 13.3), v("5VCC", 5.04, 4.4, 5.6), v("3.3VCC", 3.34, 2.9, 3.6), v("VBAT", 3.01, 2.6, 3.4),
				v("Vcpu", 1.8, 1.4, 2.1), v("VDimmAB", 1.2, 1.0, 1.4), v("5VSB", 5.01, 4.4, 5.6), v("3.3VSB", 3.31, 2.9, 3.6)}}, true
	case r + "/Chassis/1/PCIeDevices":
		return coll(r+"/Chassis/1/PCIeDevices", "NIC1", "GPU1"), true
	case r + "/Chassis/1/PCIeDevices/NIC1":
		return map[string]any{"Id": "NIC1", "Name": "Intel X722 10GbE", "Manufacturer": "Intel", "Model": "X722", "DeviceType": "MultiFunction",
			"FirmwareVersion": "4.10", "PCIeInterface": map[string]any{"PCIeType": "Gen3", "LanesInUse": 8}, "Status": ok()}, true
	case r + "/Chassis/1/PCIeDevices/GPU1":
		return map[string]any{"Id": "GPU1", "Name": "Slot 1", "Manufacturer": "Mellanox", "Model": "ConnectX-4 Lx", "DeviceType": "SingleFunction",
			"FirmwareVersion": "14.32.1010", "PCIeInterface": map[string]any{"PCIeType": "Gen3", "LanesInUse": 8}, "Status": ok()}, true
	case r + "/Managers":
		return coll(r+"/Managers", "1"), true
	case r + "/Managers/1":
		return map[string]any{"@odata.id": r + "/Managers/1", "Id": "1", "Name": "Manager", "ManagerType": "BMC", "Model": "ASPEED",
			"FirmwareVersion": "1.73.14", "UUID": "00000000-0000-0000-0000-AC1F6B000002", "DateTime": time.Now().UTC().Format(time.RFC3339),
			"DateTimeLocalOffset": "+00:00", "PowerState": "On", "Status": ok(),
			"EthernetInterfaces": link(r + "/Managers/1/EthernetInterfaces"), "NetworkProtocol": link(r + "/Managers/1/NetworkProtocol"),
			"LogServices": link(r + "/Managers/1/LogServices"),
			"Actions": map[string]any{"#Manager.Reset": map[string]any{"target": r + "/Managers/1/Actions/Manager.Reset",
				"ResetType@Redfish.AllowableValues": []string{"GracefulRestart"}}}}, true
	case r + "/Managers/1/EthernetInterfaces":
		return coll(r+"/Managers/1/EthernetInterfaces", "1"), true
	case r + "/Managers/1/EthernetInterfaces/1":
		return map[string]any{"Id": "1", "Name": "Manager Ethernet Interface", "MACAddress": "ac:1f:6b:00:00:02", "SpeedMbps": 1000,
			"FullDuplex": true, "HostName": "lab-node-1-bmc", "FQDN": "lab-node-1-bmc.home", "InterfaceEnabled": true, "LinkStatus": "LinkUp",
			"DHCPv4":        map[string]any{"DHCPEnabled": false},
			"IPv4Addresses": []any{map[string]any{"Address": "192.0.2.8", "SubnetMask": "255.255.255.0", "Gateway": "192.0.2.1", "AddressOrigin": "Static"}},
			"NameServers":   []string{"192.0.2.202", "1.1.1.1"}, "VLAN": map[string]any{"VLANEnable": false, "VLANId": 0}, "Status": ok()}, true
	case r + "/Managers/1/NetworkProtocol":
		p := func(on bool, port int) map[string]any { return map[string]any{"ProtocolEnabled": on, "Port": port} }
		return map[string]any{"Id": "NetworkProtocol", "HostName": "lab-node-1-bmc", "FQDN": "lab-node-1-bmc.home",
			"HTTP": p(true, 80), "HTTPS": p(true, 443), "IPMI": p(true, 623), "SSH": p(true, 22), "SNMP": p(false, 161),
			"VirtualMedia": p(true, 623), "KVMIP": p(true, 5900), "SSDP": p(false, 1900),
			"NTP": map[string]any{"ProtocolEnabled": true, "NTPServers": []string{"pool.ntp.org", ""}}}, true
	case r + "/Managers/1/LogServices":
		return coll(r+"/Managers/1/LogServices", "Log1"), true
	case r + "/Managers/1/LogServices/Log1":
		return map[string]any{"Id": "Log1", "Name": "Maintenance Event Log", "Entries": link(r + "/Managers/1/LogServices/Log1/Entries")}, true
	case r + "/Managers/1/LogServices/Log1/Entries":
		return entries(r+"/Managers/1/LogServices/Log1/Entries", f.bmcLog), true
	case r + "/AccountService":
		return map[string]any{"Accounts": link(r + "/AccountService/Accounts"), "MinPasswordLength": 8, "AccountLockoutThreshold": 5}, true
	case r + "/AccountService/Accounts":
		return coll(r+"/AccountService/Accounts", "2", "3"), true
	case r + "/AccountService/Accounts/2":
		return map[string]any{"Id": "2", "UserName": "ADMIN", "RoleId": "Administrator", "Enabled": true, "Locked": false}, true
	case r + "/AccountService/Accounts/3":
		return map[string]any{"Id": "3", "UserName": "monitor", "RoleId": "ReadOnly", "Enabled": true, "Locked": false}, true
	case r + "/SessionService":
		return map[string]any{"SessionTimeout": 1800, "Sessions": link(r + "/SessionService/Sessions")}, true
	case r + "/SessionService/Sessions":
		return coll(r+"/SessionService/Sessions", "7"), true
	case r + "/SessionService/Sessions/7":
		return map[string]any{"Id": "7", "UserName": "ADMIN", "Name": "User Session"}, true
	case r + "/UpdateService":
		return map[string]any{"FirmwareInventory": link(r + "/UpdateService/FirmwareInventory"), "ServiceEnabled": true}, true
	case r + "/UpdateService/FirmwareInventory":
		return coll(r+"/UpdateService/FirmwareInventory", "BMC", "BIOS"), true
	case r + "/UpdateService/FirmwareInventory/BMC":
		return map[string]any{"Id": "BMC", "Name": "BMC Firmware", "Version": "1.73.14", "Updateable": true, "ReleaseDate": "2023-05-11T00:00:00Z", "Status": ok()}, true
	case r + "/UpdateService/FirmwareInventory/BIOS":
		return map[string]any{"Id": "BIOS", "Name": "BIOS", "Version": "1.4", "Updateable": true, "ReleaseDate": "2022-09-30T00:00:00Z", "Status": ok()}, true
	}
	for i := 1; i <= 4; i++ {
		if path == fmt.Sprintf("%s/Systems/1/Memory/%d", r, i) {
			return map[string]any{"Id": fmt.Sprint(i), "Name": "Memory", "DeviceLocator": fmt.Sprintf("DIMM%c1", 'A'+i-1),
				"CapacityMiB": 32768, "OperatingSpeedMhz": 2400, "MemoryDeviceType": "DDR4", "Manufacturer": "Samsung",
				"PartNumber": "M393A4K40CB2-CTD", "SerialNumber": fmt.Sprintf("3A2B%04d", i), "ErrorCorrection": "MultiBitECC", "Status": ok()}, true
		}
		if path == fmt.Sprintf("%s/Systems/1/EthernetInterfaces/%d", r, i) {
			state := "LinkUp"
			if i > 2 {
				state = "LinkDown"
			}
			return map[string]any{"Id": fmt.Sprint(i), "Name": fmt.Sprintf("LAN%d", i), "MACAddress": fmt.Sprintf("ac:1f:6b:00:01:0%d", i),
				"SpeedMbps": 10000, "LinkStatus": state, "Status": ok()}, true
		}
	}
	for i, d := range []struct{ model, media string }{{"Samsung SSD 970 EVO Plus 1TB", "SSD"}, {"ST4000NM0035", "HDD"}, {"ST4000NM0035", "HDD"}} {
		if path == fmt.Sprintf("%s/Systems/1/Storage/HA-RAID/Drives/%d", r, i) {
			st := ok()
			if i == 2 {
				st = warn()
			}
			return map[string]any{"Id": fmt.Sprint(i), "Name": fmt.Sprintf("Disk.Bay.%d", i), "Model": d.model, "MediaType": d.media,
				"CapacityBytes": []int64{1000204886016, 4000787030016, 4000787030016}[i], "Protocol": "SATA", "SerialNumber": fmt.Sprintf("S4EWNX0R%04d", i),
				"Revision": "2B2QEXM7", "FailurePredicted": i == 2, "Status": st}, true
		}
	}
	return nil, false
}

func entries(base string, list []map[string]any) map[string]any {
	var m []any
	for i := len(list) - 1; i >= 0; i-- {
		e := map[string]any{"@odata.id": base + "/" + list[i]["Id"].(string)}
		for k, v := range list[i] {
			e[k] = v
		}
		m = append(m, e)
	}
	return map[string]any{"@odata.id": base, "Members": m, "Members@odata.count": len(m)}
}

func (f *fakeBMC) entry(path string) (map[string]any, bool) {
	for _, src := range []struct {
		base string
		list []map[string]any
	}{{"/redfish/v1/Systems/1/LogServices/Log1/Entries/", f.sel}, {"/redfish/v1/Managers/1/LogServices/Log1/Entries/", f.bmcLog}} {
		if id, found := strings.CutPrefix(path, src.base); found {
			for _, e := range src.list {
				if e["Id"] == id {
					return e, true
				}
			}
		}
	}
	return nil, false
}

func (f *fakeBMC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/cgi/") {
		f.serveCGI(w, r)
		return
	}
	if u, p, okAuth := r.BasicAuth(); !okAuth || u != fakeUser || p != fakePass {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"code":"Base.v1_4_0.GeneralError","message":"Unauthorized","@Message.ExtendedInfo":[{"Message":"The request requires user authentication.","Resolution":"None"}]}}`)
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch r.Method {
	case http.MethodGet:
		obj, found := f.resource(path)
		if !found {
			obj, found = f.entry(path)
		}
		if !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"message":"resource not found"}}`)
			return
		}
		if e, ok := obj["@odata.etag"].(string); ok {
			w.Header().Set("ETag", e)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(obj)
	case http.MethodPatch:
		if r.Header.Get("If-Match") == "" {
			w.WriteHeader(http.StatusPreconditionRequired)
			_, _ = io.WriteString(w, `{"error":{"message":"If-Match header required"}}`)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch path {
		case "/redfish/v1/Systems/1", "/redfish/v1/Chassis/1":
			if led, ok := body["IndicatorLED"].(string); ok {
				f.led = led
			}
			if b, ok := body["Boot"].(map[string]any); ok {
				for k, v := range b {
					f.boot[k] = v
				}
			}
			f.etag++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	case http.MethodPost:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch path {
		case "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset":
			t, _ := body["ResetType"].(string)
			f.resets = append(f.resets, t)
			switch t {
			case "On", "ForceOn":
				f.power = "On"
			case "ForceOff", "GracefulShutdown":
				f.power = "Off"
			case "GracefulRestart", "ForceRestart", "Nmi":
			default:
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"@Message.ExtendedInfo":[{"Message":"The value for ResetType is not allowed.","Resolution":"Use an allowable value."}]}}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/redfish/v1/Systems/1/LogServices/Log1/Actions/LogService.ClearLog":
			f.sel = nil
			w.WriteHeader(http.StatusNoContent)
		case "/redfish/v1/Managers/1/Actions/Manager.Reset":
			f.resets = append(f.resets, "BMC")
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

const fakeSID = "fakesid0123456789"

func (f *fakeBMC) serveCGI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/cgi/login.cgi" {
		_ = r.ParseForm()
		if r.PostFormValue("name") != fakeUser || r.PostFormValue("pwd") != fakePass {
			_, _ = io.WriteString(w, "<html>ERROR: Invalid Username or Password</html>")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "SID", Value: fakeSID, Path: "/"})
		_, _ = io.WriteString(w, "<html><script>self.location='../cgi/url_redirect.cgi?url_name=mainmenu';</script></html>")
		return
	}
	if ck, err := r.Cookie("SID"); err != nil || ck.Value != fakeSID {
		w.WriteHeader(http.StatusFound)
		return
	}
	switch {
	case r.URL.Path == "/cgi/url_redirect.cgi" && r.URL.Query().Get("url_name") == "topmenu":
		_, _ = io.WriteString(w, `<script>SmcCsrfInsert ("CSRF_TOKEN", "fakecsrf");</script>`)
	case r.URL.Path == "/cgi/CapturePreview.cgi":
		if r.Header.Get("Csrf_token") != "fakecsrf" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, `<?xml version="1.0"?><IPMI><PREVIEW STATUS="OK"/></IPMI>`)
	case r.URL.Path == "/cgi/url_redirect.cgi" && r.URL.Query().Get("url_name") == "Snapshot":
		w.Header().Set("Content-Type", "image/bmp")
		_, _ = w.Write(fakeScreen(f.power == "On"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// fakeScreen draws a text console as a 24-bit BMP: dark background, light
// lines of "text" blocks, the shape of a Linux login prompt.
func fakeScreen(on bool) []byte {
	const w, h = 640, 480
	stride := ((w*24 + 31) / 32) * 4
	var buf bytes.Buffer
	buf.WriteString("BM")
	le := binary.LittleEndian
	_ = binary.Write(&buf, le, uint32(54+stride*h))
	_ = binary.Write(&buf, le, uint32(0))
	_ = binary.Write(&buf, le, uint32(54))
	for _, v := range []any{uint32(40), int32(w), int32(h), uint16(1), uint16(24), uint32(0), uint32(stride * h), int32(2835), int32(2835), uint32(0), uint32(0)} {
		_ = binary.Write(&buf, le, v)
	}
	pix := make([]byte, stride*h)
	lines := []int{38, 22, 0, 50, 31, 0, 44, 12}
	for y := 0; y < h; y++ {
		top := h - 1 - y
		for x := 0; x < w; x++ {
			v := byte(16)
			if on {
				line, in := top/20, top%20
				if line < len(lines) && in >= 4 && in < 16 {
					col := x / 10
					if col >= 1 && col <= lines[line] && (x%10) < 8 && (col*7+line*3)%11 != 0 {
						v = 200
					}
				}
			}
			p := y*stride + x*3
			pix[p], pix[p+1], pix[p+2] = v, v, v
		}
	}
	buf.Write(pix)
	return buf.Bytes()
}

// selfSigned makes a throwaway certificate, like the one a BMC ships.
func selfSigned() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "IPMI"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

func runFake(addr string) error {
	cert, err := selfSigned()
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: newFakeBMC(), TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}}}
	return srv.ListenAndServeTLS("", "")
}
