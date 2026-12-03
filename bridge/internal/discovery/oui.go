package discovery

import (
	"fmt"
	"strings"
)

// NormalizeMAC converts BSD/macOS (`0:1a:2b:...`), hyphenated, or dotted MAC strings
// into canonical uppercase colon-separated form (`00:1A:2B:3C:4D:5E`).
func NormalizeMAC(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "(incomplete)") {
		return ""
	}
	s = strings.ReplaceAll(s, "-", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		// Try compact 12-hex format
		clean := strings.ReplaceAll(strings.ReplaceAll(s, ":", ""), ".", "")
		if len(clean) == 12 {
			parts = []string{clean[0:2], clean[2:4], clean[4:6], clean[6:8], clean[8:10], clean[10:12]}
		} else {
			return ""
		}
	}
	out := make([]string, 6)
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if len(p) == 0 || len(p) > 2 {
			return ""
		}
		if len(p) == 1 {
			p = "0" + p
		}
		for _, ch := range p {
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
				return ""
			}
		}
		out[i] = strings.ToUpper(p)
	}
	mac := strings.Join(out, ":")
	if mac == "FF:FF:FF:FF:FF:FF" || mac == "00:00:00:00:00:00" {
		return ""
	}
	return mac
}

// LookupVendor returns the hardware vendor name from an embedded offline IEEE OUI table.
// It also detects locally administered (randomized) MAC addresses cleanly.
func LookupVendor(mac string) string {
	norm := NormalizeMAC(mac)
	if len(norm) < 8 {
		return ""
	}
	prefix := norm[:8]
	if v, ok := ouiVendors[prefix]; ok {
		return v
	}
	// Check IEEE locally administered bit (bit 1 of first octet)
	var firstByte uint8
	if _, err := fmt.Sscanf(norm[:2], "%02X", &firstByte); err == nil && firstByte&0x02 != 0 {
		return "Private/Randomized MAC"
	}
	return ""
}

// Embedded offline OUI prefix table covering common smart-home, audio/video,
// camera, XR headset, router, and compute vendors.
var ouiVendors = map[string]string{
	// Apple
	"00:03:93": "Apple", "00:0A:95": "Apple", "00:11:24": "Apple", "00:16:CB": "Apple",
	"00:17:F2": "Apple", "00:1B:63": "Apple", "00:1E:C2": "Apple", "00:21:E9": "Apple",
	"00:23:12": "Apple", "00:23:DF": "Apple", "00:25:00": "Apple", "00:25:BC": "Apple",
	"00:26:BB": "Apple", "04:0C:CE": "Apple", "04:DB:56": "Apple", "08:66:98": "Apple",
	"0C:4D:E9": "Apple", "10:DD:B1": "Apple", "14:10:9F": "Apple", "18:AF:61": "Apple",
	"1C:36:BB": "Apple", "20:C9:D0": "Apple", "24:A0:74": "Apple", "28:CF:DA": "Apple",
	"28:CF:E9": "Apple", "2C:F0:EE": "Apple", "34:36:3B": "Apple", "38:C9:86": "Apple",
	"3C:07:54": "Apple", "3C:15:C2": "Apple", "3C:22:FB": "Apple", "40:6C:8F": "Apple",
	"44:D8:84": "Apple", "48:D7:05": "Apple", "4C:32:75": "Apple", "50:EA:D6": "Apple",
	"54:26:96": "Apple", "58:55:CA": "Apple", "5C:F9:38": "Apple", "60:03:08": "Apple",
	"60:F8:1D": "Apple", "64:A5:C3": "Apple", "68:5B:35": "Apple", "6C:40:08": "Apple",
	"70:56:81": "Apple", "70:EC:E4": "Apple", "74:E1:B6": "Apple", "78:31:C1": "Apple",
	"78:4F:43": "Apple", "7C:D1:C3": "Apple", "80:E6:50": "Apple", "84:38:35": "Apple",
	"88:66:5A": "Apple", "8C:85:90": "Apple", "90:72:40": "Apple", "94:E9:6A": "Apple",
	"98:01:A7": "Apple", "9C:20:7B": "Apple", "A4:5E:60": "Apple", "A4:83:E7": "Apple",
	"A8:20:66": "Apple", "A8:5C:2C": "Apple", "AC:BC:32": "Apple", "B0:34:95": "Apple",
	"B4:F0:AB": "Apple", "B8:09:8A": "Apple", "B8:E8:56": "Apple", "BC:52:B7": "Apple",
	"BC:D0:74": "Apple", "C0:CC:F8": "Apple", "C4:2C:03": "Apple", "C8:2A:14": "Apple",
	"C8:69:CD": "Apple", "CC:08:E0": "Apple", "D0:03:4B": "Apple", "D4:9A:20": "Apple",
	"D8:30:62": "Apple", "DC:2B:2A": "Apple", "E0:AC:CB": "Apple", "E4:CE:8F": "Apple",
	"E8:80:2E": "Apple", "EC:35:86": "Apple", "F0:18:98": "Apple", "F0:B4:79": "Apple",
	"F4:5C:89": "Apple", "F8:1E:DF": "Apple", "FC:25:3F": "Apple", "FC:FC:48": "Apple",

	// Samsung Electronics (TVs, Q990H Soundbars, SmartThings)
	"00:07:AB": "Samsung", "00:12:FB": "Samsung", "00:15:B9": "Samsung", "00:16:32": "Samsung",
	"00:17:C9": "Samsung", "00:1A:8A": "Samsung", "00:1D:25": "Samsung", "00:21:19": "Samsung",
	"00:23:39": "Samsung", "00:24:54": "Samsung", "00:26:37": "Samsung", "08:D4:2B": "Samsung",
	"10:1D:C0": "Samsung", "14:49:E0": "Samsung", "18:3A:2D": "Samsung", "20:64:32": "Samsung",
	"24:4B:81": "Samsung", "28:98:7B": "Samsung", "30:07:4D": "Samsung", "34:23:BA": "Samsung",
	"38:01:97": "Samsung", "40:0E:85": "Samsung", "44:F4:59": "Samsung", "48:44:F7": "Samsung",
	"4C:BC:A5": "Samsung", "50:CC:F8": "Samsung", "54:40:AD": "Samsung", "5C:0A:5B": "Samsung",
	"60:AF:6D": "Samsung", "64:B3:10": "Samsung", "68:27:37": "Samsung", "70:F9:27": "Samsung",
	"78:47:1D": "Samsung", "7C:1C:68": "Samsung", "80:57:19": "Samsung", "84:25:DB": "Samsung",
	"88:32:9B": "Samsung", "8C:71:F8": "Samsung", "90:18:7C": "Samsung", "94:35:0A": "Samsung",
	"98:52:B1": "Samsung", "A0:82:1F": "Samsung", "A8:06:00": "Samsung", "AC:5F:3E": "Samsung",
	"B0:EC:71": "Samsung", "B4:07:F9": "Samsung", "BC:14:85": "Samsung", "C0:BD:D1": "Samsung",
	"C4:57:6E": "Samsung", "C8:BA:94": "Samsung", "CC:07:AB": "Samsung", "D0:22:BE": "Samsung",
	"D4:E8:B2": "Samsung", "D8:90:E8": "Samsung", "E4:7C:F9": "Samsung", "E8:50:8B": "Samsung",
	"EC:1F:72": "Samsung", "F0:25:B7": "Samsung", "F4:42:8F": "Samsung", "FC:A1:3E": "Samsung",

	// LG Electronics (webOS OLED / Smart TVs)
	"00:1C:62": "LG Electronics", "00:1E:75": "LG Electronics", "00:1F:6B": "LG Electronics",
	"00:22:A9": "LG Electronics", "00:24:83": "LG Electronics", "00:26:E2": "LG Electronics",
	"00:34:DA": "LG Electronics", "00:AA:70": "LG Electronics", "00:E0:91": "LG Electronics",
	"04:4E:AF": "LG Electronics", "08:D4:6A": "LG Electronics", "10:68:3F": "LG Electronics",
	"14:C9:13": "LG Electronics", "20:3D:BD": "LG Electronics", "2C:54:CF": "LG Electronics",
	"34:4D:F7": "LG Electronics", "38:8C:50": "LG Electronics", "3C:BD:D8": "LG Electronics",
	"40:B0:FA": "LG Electronics", "48:59:29": "LG Electronics", "50:55:27": "LG Electronics",
	"58:A2:B5": "LG Electronics", "64:99:5D": "LG Electronics", "6C:D6:8A": "LG Electronics",
	"70:05:14": "LG Electronics", "74:A7:22": "LG Electronics", "78:5D:C8": "LG Electronics",
	"7C:1C:4E": "LG Electronics", "88:03:55": "LG Electronics", "8C:3A:E3": "LG Electronics",
	"98:D6:F7": "LG Electronics", "A0:39:F7": "LG Electronics", "A8:16:B2": "LG Electronics",
	"A8:23:FE": "LG Electronics", "B4:E6:2A": "LG Electronics", "BC:F5:AC": "LG Electronics",
	"C4:36:6C": "LG Electronics", "CC:2D:8C": "LG Electronics", "D0:13:FD": "LG Electronics",
	"D8:0D:17": "LG Electronics", "E8:5B:5B": "LG Electronics", "F8:0C:F3": "LG Electronics",

	// Xiaomi / Mi Home / Lumi / Aqara / Yeelight / Roborock
	"00:9E:C8": "Xiaomi", "04:CF:8C": "Xiaomi", "0C:1D:AF": "Xiaomi", "10:2A:B3": "Xiaomi",
	"14:F6:5A": "Xiaomi", "18:59:36": "Xiaomi", "20:47:DA": "Xiaomi", "28:6C:07": "Xiaomi",
	"28:E3:1F": "Xiaomi", "34:80:B3": "Xiaomi", "34:CE:00": "Xiaomi", "38:A4:ED": "Xiaomi",
	"3C:BD:3E": "Xiaomi", "40:31:3C": "Xiaomi", "44:23:7C": "Xiaomi", "4C:49:E3": "Xiaomi",
	"50:64:2B": "Xiaomi", "50:8F:4C": "Xiaomi", "54:48:E6": "Xiaomi", "58:44:98": "Xiaomi",
	"5C:E5:0C": "Xiaomi", "64:09:80": "Xiaomi", "64:B4:73": "Xiaomi", "64:CC:2E": "Xiaomi",
	"68:DF:DD": "Xiaomi", "74:23:44": "Xiaomi", "74:51:BA": "Xiaomi", "78:02:F8": "Xiaomi",
	"78:11:DC": "Xiaomi", "7C:1D:D9": "Xiaomi", "7C:49:EB": "Xiaomi", "80:AD:16": "Xiaomi",
	"84:F3:EB": "Xiaomi/Espressif", "88:C3:97": "Xiaomi", "8C:BE:BE": "Xiaomi",
	"98:FA:E3": "Xiaomi", "9C:99:A0": "Xiaomi", "A4:50:46": "Xiaomi", "AC:C1:EE": "Xiaomi",
	"B0:E2:35": "Xiaomi", "C4:0B:CB": "Xiaomi", "C4:6A:B7": "Xiaomi", "D4:97:0B": "Xiaomi",
	"EC:41:18": "Xiaomi", "F0:B4:29": "Xiaomi", "F4:8B:32": "Xiaomi", "F8:A4:5F": "Xiaomi",
	"54:EF:44": "Aqara/Lumi", "00:15:8D": "Aqara/Lumi", "7C:49:E1": "Yeelight",
	"B0:4A:39": "Roborock",

	// Sony
	"00:01:4A": "Sony", "00:13:A9": "Sony", "00:1A:80": "Sony", "00:1D:BA": "Sony",
	"00:24:BE": "Sony", "04:5D:4B": "Sony", "10:4F:A8": "Sony", "28:0D:FC": "Sony",
	"30:17:C8": "Sony", "40:B8:37": "Sony", "54:42:49": "Sony", "70:9E:29": "Sony",
	"78:84:3C": "Sony", "AC:9B:0A": "Sony", "BC:60:A7": "Sony", "D8:D4:3C": "Sony",
	"F0:BF:97": "Sony", "FC:0F:E6": "Sony",

	// Google / Nest / Chromecast
	"00:1A:11": "Google", "18:B4:30": "Google Nest", "1C:F2:9A": "Google", "20:DF:B9": "Google",
	"30:FD:38": "Google", "3C:5A:B4": "Google", "44:07:0B": "Google", "48:D6:D5": "Google",
	"54:60:09": "Google", "64:16:66": "Google Nest", "6C:AD:F8": "Google", "7C:D9:5C": "Google",
	"94:EB:2C": "Google", "A4:77:33": "Google", "D8:6C:63": "Google", "E4:F0:42": "Google",
	"F4:F5:D8": "Google", "F4:F5:E8": "Google",

	// Philips Hue / Signify / Sonos / Bose / Nanoleaf / SwitchBot / Shelly
	"00:17:88": "Philips Hue", "EC:B5:FA": "Philips Hue",
	"00:0E:58": "Sonos", "34:7E:5C": "Sonos", "48:A6:B8": "Sonos", "5C:AA:FD": "Sonos",
	"78:28:CA": "Sonos", "94:9F:3E": "Sonos", "B8:E9:37": "Sonos", "C4:38:75": "Sonos",
	"00:0C:8A": "Bose", "04:52:C7": "Bose", "2C:41:A1": "Bose", "60:AB:D2": "Bose",
	"00:55:DA": "Nanoleaf", "E8:68:E7": "Espressif/Shelly", "A8:03:2A": "Espressif",

	// Espressif / Tuya / Matter IoT
	"18:FE:34": "Espressif", "24:0A:C4": "Espressif", "24:62:AB": "Espressif",
	"24:6F:28": "Espressif", "30:AE:A4": "Espressif", "3C:61:05": "Espressif",
	"3C:71:BF": "Espressif", "40:F5:20": "Espressif", "48:3F:DA": "Espressif",
	"5C:CF:7F": "Espressif", "60:01:94": "Espressif", "7C:9E:BD": "Espressif",
	"80:7D:3A": "Espressif", "84:0D:8E": "Espressif", "84:CC:A8": "Espressif",
	"94:B9:7E": "Espressif", "A4:CF:12": "Espressif", "AC:67:B2": "Espressif",
	"B4:E6:2D": "Espressif", "BC:DD:C2": "Espressif", "C4:4F:33": "Espressif",
	"CC:50:E3": "Espressif", "DC:4F:22": "Espressif", "EC:FA:BC": "Espressif",
	"F4:CF:A2": "Espressif", "D8:F1:5B": "Tuya/Espressif",

	// IP Cameras: Hikvision, Dahua, Reolink, Axis, Ubiquiti, TP-Link/Tapo, EZVIZ
	"00:40:8C": "Axis Communications", "AC:CC:8E": "Axis Communications", "B8:A4:4F": "Axis Communications",
	"18:68:CB": "Hikvision", "28:57:BE": "Hikvision", "44:19:B6": "Hikvision",
	"4C:BD:8F": "Hikvision", "54:C4:15": "Hikvision", "64:DB:8B": "Hikvision",
	"80:7C:62": "Hikvision", "A4:14:37": "Hikvision", "B4:A3:82": "Hikvision",
	"BC:AD:28": "Hikvision", "C0:56:E3": "Hikvision", "C4:2F:90": "Hikvision",
	"E0:BA:AD": "Hikvision", "EC:71:DB": "Reolink", "9C:8E:CD": "Amcrest/Dahua",
	"14:A7:8B": "Dahua", "3C:EF:8C": "Dahua", "4C:11:BF": "Dahua",
	"90:02:A9": "Dahua", "A0:BD:1D": "Dahua", "E0:50:8B": "Dahua",
	"00:15:6D": "Ubiquiti", "04:18:D6": "Ubiquiti", "18:E8:29": "Ubiquiti",
	"24:A4:3C": "Ubiquiti", "44:D9:E7": "Ubiquiti", "68:72:51": "Ubiquiti",
	"74:83:C2": "Ubiquiti", "78:8A:20": "Ubiquiti", "80:2A:A8": "Ubiquiti",
	"B4:FB:E4": "Ubiquiti", "DC:9F:DB": "Ubiquiti", "E0:63:DA": "Ubiquiti",
	"F0:9F:C2": "Ubiquiti", "FC:EC:DA": "Ubiquiti",
	"00:27:19": "TP-Link", "14:CC:20": "TP-Link", "1C:3B:F3": "TP-Link",
	"30:B5:C2": "TP-Link", "50:C7:BF": "TP-Link/Tapo", "54:AF:97": "TP-Link/Tapo",
	"60:32:B1": "TP-Link", "74:DA:88": "TP-Link", "98:DA:C4": "TP-Link/Tapo",
	"AC:84:C6": "TP-Link/Tapo", "B0:BE:76": "TP-Link", "C0:25:E9": "TP-Link",
	"D8:07:B6": "TP-Link", "E4:C3:2A": "TP-Link", "F4:F2:6D": "TP-Link",

	// PICO / ByteDance / Meta / Valve / XR Headsets
	"2C:26:17": "Meta/Oculus", "78:C5:E5": "Meta/Oculus", "CC:A1:74": "Meta/Oculus",
	"2C:F4:32": "PICO/IoT", "88:B4:A6": "Pico Interactive",

	// Compute / NAS / SBC / Network
	"28:CD:C1": "Raspberry Pi", "B8:27:EB": "Raspberry Pi", "D8:3A:DD": "Raspberry Pi",
	"DC:A6:32": "Raspberry Pi", "E4:5F:01": "Raspberry Pi",
	"00:11:32": "Synology", "90:09:D0": "Synology",
	"00:08:9B": "QNAP", "24:5E:BE": "QNAP",
	"00:04:4B": "NVIDIA", "48:B0:2D": "NVIDIA",
	"00:1B:21": "Intel", "00:1E:67": "Intel", "3C:97:0E": "Intel", "8C:8D:28": "Intel",
	"00:E0:4C": "Realtek", "52:54:00": "QEMU/KVM", "00:0C:29": "VMware",
	"00:15:5D": "Microsoft Hyper-V",
	"00:0C:43": "Ralink/MediaTek", "04:95:E6": "Tenda", "28:2C:B2": "TP-Link",
	"04:D4:C4": "ASUS", "08:60:6E": "ASUS", "1C:87:2C": "ASUS", "2C:FD:A1": "ASUS",
	"38:D5:47": "ASUS", "50:46:5D": "ASUS", "AC:9E:17": "ASUS", "F8:32:E4": "ASUS",
	"00:1E:58": "D-Link", "00:26:5A": "D-Link", "00:1F:33": "Netgear", "A0:40:A0": "Netgear",
	"00:18:82": "Huawei", "00:E0:FC": "Huawei", "48:46:FB": "Huawei", "70:72:3C": "Huawei",
	"9C:28:EF": "Huawei", "C8:D1:5E": "Huawei",
}
