# Apex Scanner

A fast, interactive network scanner for discovering devices and HTTP/HTTPS services across multiple VLAN subnets.

Apex Scanner is designed primarily for local networks and infrastructure environments where quickly identifying reachable devices, web interfaces, and common TCP services is useful.

## Features

* ⚡ High-concurrency TCP scanning
* 🌐 Scan multiple VLAN subnets
* 🔎 Common TCP service detection
* 🌍 HTTP and HTTPS endpoint detection
* 📊 Live scan progress with percentage completion
* 🖥️ Interactive terminal UI
* ⌨️ Arrow-key navigation
* ☑️ Interactive multi-VLAN selection
* 📋 Scrollable live results
* 🎨 Colored terminal interface
* 🔗 Open discovered web interfaces directly in your browser
* 🚀 Configurable scan concurrency and timeouts
* 🪟 Windows support

## Screenshots

*Add screenshots here.*

## How It Works

Apex Scanner first detects the network interfaces available on the host.

You can then select the interface you want to use for scanning and choose one or more VLANs.

The scanner maps VLAN IDs to `192.168.x.0/24` subnets:

| VLAN | Subnet             |
| ---: | ------------------ |
|    0 | `192.168.0.0/24`   |
|    1 | `192.168.1.0/24`   |
|    2 | `192.168.2.0/24`   |
|    3 | `192.168.3.0/24`   |
|    4 | `192.168.4.0/24`   |
|  ... | ...                |
|  255 | `192.168.255.0/24` |

For example, selecting VLANs `0`, `3`, and `4` scans:

```text
192.168.0.0/24
192.168.3.0/24
192.168.4.0/24
```

Each `/24` contains up to 254 host addresses.

## Interactive Interface

### Network Selection

Apex Scanner displays the network interfaces detected on the machine.

Use the arrow keys to navigate and `Enter` to select the interface.

```text
AVAILABLE NETWORK INTERFACES

  [0] Radmin VPN        26.0.0.0/8
  [1] Ethernet          192.168.5.0/24    DEFAULT ROUTE

Select network interface
```

### VLAN Selection

VLANs can be selected using an interactive multi-select interface.

```text
Select VLANs to scan

  ◉ VLAN 0     192.168.0.0/24
  ○ VLAN 1     192.168.1.0/24
  ○ VLAN 2     192.168.2.0/24
  ◉ VLAN 3     192.168.3.0/24
  ○ VLAN 4     192.168.4.0/24
```

Use:

* `↑` / `↓` — Navigate
* `Space` — Select/deselect
* `Enter` — Start scanning
* `/` — Filter options

## Live Scanning

The scanner displays progress while scanning rather than waiting until completion.

```text
◈ VLAN HTTP/HTTPS DEVICE SCANNER

Scanning 187 / 254 addresses  73.6%

█████████████████████████░░░░░░░░░

VLAN 0     192.168.0.9    HTTP: 5000
VLAN 0     192.168.0.12   HTTP: 80
VLAN 3     192.168.3.21   HTTPS: 443
```

Devices are added to the results as soon as they are discovered.

## Device Results

Discovered devices are displayed in a scrollable results view.

Example:

```text
VLAN 0     192.168.0.9    HTTP: 5000
VLAN 0     192.168.0.12   HTTP: 80
VLAN 0     192.168.0.23   HTTPS: 443
VLAN 3     192.168.3.21   HTTP: 8080
```

After scanning completes, use the arrow keys to select a device.

Press `Enter` to open its detected HTTP/HTTPS interface in the default browser.

```text
↑/↓ select device
Enter open in browser
PgUp/PgDn scroll
Home/End jump
q quit
```

## Port & Service Detection

The scanner checks common network and infrastructure services, including:

* HTTP
* HTTPS
* RTSP
* SSH
* FTP
* Telnet
* DNS
* SMB
* IPP
* UPnP
* Common CCTV/NVR services
* Configured TCP services

HTTP/HTTPS detection is performed against commonly used web-service ports, including:

```text
80
81
443
5000
5001
8000
8001
8080
8081
8088
8181
8443
8888
9000
9080
9443
```

Additional TCP services can be configured in the scanner source.

## Performance

Apex Scanner uses concurrent TCP connections to scan hosts in parallel.

The scanner can be tuned using:

```go
const (
    requestTimeout = 500 * time.Millisecond
    tcpTimeout     = 100 * time.Millisecond
    workers        = 2048
)
```

### Configuration

| Setting          | Purpose                         |
| ---------------- | ------------------------------- |
| `requestTimeout` | HTTP/HTTPS request timeout      |
| `tcpTimeout`     | TCP connection timeout          |
| `workers`        | Maximum concurrent scan workers |

Higher concurrency can significantly improve scan speed on low-latency LANs, but excessive concurrency may increase packet loss or overwhelm the host/network.

## Installation

### Download a Release

Download the latest binary from the repository's **Releases** page.

On Windows:

```powershell
.\apexScanner.exe
```

### Build From Source

Clone the repository:

```bash
git clone <repository-url>
cd apexScanner
```

Install dependencies:

```bash
go mod tidy
```

Build:

```bash
go build -o apexScanner .
```

On Windows:

```powershell
go build -o apexScanner.exe .
```

Run:

```powershell
.\apexScanner.exe
```

## Requirements

* Go 1.24+ recommended
* Network interface with access to the target networks
* Permission to scan the target network

The application currently targets local/private network environments.

## Network Considerations

Apex Scanner generates target subnets according to the VLAN mapping used by the application.

For example:

```text
VLAN 0 → 192.168.0.0/24
VLAN 3 → 192.168.3.0/24
VLAN 4 → 192.168.4.0/24
```

Selecting a VLAN in the application does **not itself configure an 802.1Q VLAN interface or tag packets**.

Actual connectivity depends on the host's:

* Network adapter
* Operating system
* VLAN configuration
* Routing table
* Switch configuration
* Router/firewall configuration

If the host cannot reach a target subnet, increasing scanner concurrency will not make that subnet reachable.

## Use Cases

Apex Scanner can be useful for:

* CCTV/network infrastructure discovery
* NVR discovery
* Finding device web interfaces
* Network troubleshooting
* Identifying exposed services
* Local network inventory
* Testing VLAN connectivity
* Discovering devices with custom HTTP services

## Example

Suppose a device exposes a service at:

```text
192.168.0.9:5000
```

Select:

```text
VLAN 0
```

The scanner scans:

```text
192.168.0.1
192.168.0.2
...
192.168.0.254
```

When it reaches the device, the result can appear as:

```text
VLAN 0     192.168.0.9     HTTP: 5000
```

After the scan finishes, select the device and press `Enter` to open:

```text
http://192.168.0.9:5000
```

in the default browser.

## Tech Stack

Apex Scanner is written in Go and uses the Charmbracelet ecosystem for its terminal UI.

* [Go](https://go.dev/)
* [Bubble Tea](https://github.com/charmbracelet/bubbletea)
* [Bubbles](https://github.com/charmbracelet/bubbles)
* [Huh](https://github.com/charmbracelet/huh)
* [Lip Gloss](https://github.com/charmbracelet/lipgloss)

## Roadmap

Potential future improvements:

* [ ] ARP-based host discovery
* [ ] Faster host discovery before port scanning
* [ ] Actual VLAN interface/tag support
* [ ] Configurable subnet mappings
* [ ] Custom port profiles
* [ ] Export results to JSON/CSV
* [ ] Device/vendor identification
* [ ] MAC address discovery
* [ ] OS/device fingerprinting
* [ ] Saved scan profiles
* [ ] Scan history
* [ ] Additional protocol detection

## Security & Authorization

**Only scan networks and devices that you own or have explicit permission to test.**

Network scanning generates connection attempts and can trigger intrusion detection systems, firewalls, logging, or device security mechanisms.

The authors are not responsible for unauthorized use of this software.

## License

See the `LICENSE` file in this repository for licensing information.
