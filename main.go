package main

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"os/exec"
	"runtime"
	
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	huh "charm.land/huh/v2"

	"charm.land/lipgloss/v2"
)


var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#A78BFA")).
			MarginBottom(1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8"))

	statusStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#38BDF8"))

	completeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#4ADE80"))

	errorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#F87171"))

	progressLabelStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#C084FC"))

	vlanStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#A78BFA"))

	ipStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#22D3EE"))

	httpStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#4ADE80"))

	httpsStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#60A5FA"))

	serviceStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FBBF24"))

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B"))

	resultPanelStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#475569")).
				Padding(0, 1)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B")).
			Italic(true)

	selectedRowStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF"))

	linkStyle = lipgloss.NewStyle().
		Bold(true).
		Underline(true).
		Foreground(lipgloss.Color("#22D3EE"))

	selectedLinkStyle = lipgloss.NewStyle().
		Bold(true).
		Underline(true).
		Foreground(lipgloss.Color("#4ADE80"))

	cursorStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#4ADE80"))
)

type scanProgressMsg struct {
	done  int
	total int
}

type scanFoundMsg struct {
	result Result
}

type scanFinishedMsg struct {
	results []Result
}

type scanModel struct {
	results []Result

	viewport viewport.Model
	progress progress.Model

	done  int
	total int

	finished bool

	// Selected result row.
	cursor int
}

func newScanModel(total int) scanModel {
	vp := viewport.New(
		viewport.WithWidth(110),
		viewport.WithHeight(18),
	)

	p := progress.New(
		progress.WithWidth(60),
	)

	return scanModel{
		viewport: vp,
		progress: p,
		total:    total,
	}
}

type ServicePort struct {
	Port        int
	Name        string
	PortIsHTTP  bool
	PortIsHTTPS bool
}

type scanResultMsg struct {
	result Result
}

type scanDoneMsg struct{}

type scanTickMsg struct{}

func (m scanModel) Init() tea.Cmd {
	return tea.Batch(
		scanTick(),
	)
}

func scanTick() tea.Cmd {
	return tea.Tick(
		100*time.Millisecond,
		func(time.Time) tea.Msg {
			return scanTickMsg{}
		},
	)
}

const (
	requestTimeout = 700 * time.Millisecond
	tcpTimeout     = 150 * time.Millisecond
	workers        = 1024
)

var httpPorts = []int{
	80,
	81,
	443,
	5000,
	5001,
	8000,
	8001,
	8080,
	8081,
	8088,
	8181,
	8443,
	8888,
	9000,
	9080,
	9443,
}

var tcpPorts = []ServicePort{
	{Port: 21, Name: "FTP"},
	{Port: 22, Name: "SSH"},
	{Port: 23, Name: "Telnet"},
	{Port: 53, Name: "DNS"},
	{Port: 80, Name: "HTTP", PortIsHTTP: true},
	{Port: 81, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 135, Name: "MSRPC"},
	{Port: 139, Name: "NetBIOS"},
	{Port: 443, Name: "HTTPS", PortIsHTTPS: true},
	{Port: 445, Name: "SMB"},
	{Port: 554, Name: "RTSP"},
	{Port: 631, Name: "IPP"},
	{Port: 8000, Name: "Hikvision"},
	{Port: 8001, Name: "CCTV"},
	{Port: 8080, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 8081, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 8088, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 8443, Name: "HTTPS-alt", PortIsHTTPS: true},
	{Port: 8554, Name: "RTSP-alt"},
	{Port: 8888, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 9000, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 9080, Name: "HTTP-alt", PortIsHTTP: true},
	{Port: 37777, Name: "Dahua"},
	{Port: 37778, Name: "Dahua"},
	{Port: 34567, Name: "CCTV"},
	{Port: 49152, Name: "UPnP"},
}


type Subnet struct {
	Interface string
	Network   *net.IPNet

	VLAN      int
	VLANKnown bool

	IsDefault bool
}

type Result struct {
	IP        string
	Interface string

	VLAN      int
	VLANKnown bool

	HTTPPorts  []int
	HTTPSPorts []int
	Services   []ServicePort
}

var httpClient = &http.Client{
	Timeout: requestTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// We only care whether the service responds.
		return http.ErrUseLastResponse
	},
}

var httpsClient = &http.Client{
	Timeout: requestTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{
			// CCTV/NVR devices frequently use self-signed certificates.
			InsecureSkipVerify: true,
		},
	},
}

func main() {
	fmt.Println(
		titleStyle.Render(
			"╭──────────────────────────────────────╮",
		),
	)

	fmt.Println(
		titleStyle.Render(
			"│   ◈ VLAN HTTP/HTTPS DEVICE SCANNER  │",
		),
	)

	fmt.Println(
		titleStyle.Render(
			"╰──────────────────────────────────────╯",
		),
	)

	fmt.Println()

	subnets := discoverSubnets()

	if len(subnets) == 0 {
		fmt.Println("No IPv4 interfaces/subnets found.")
		return
	}

	// ------------------------------------------------------------
	// STEP 1 — SELECT NETWORK
	// ------------------------------------------------------------

	fmt.Println(
		subtitleStyle.Render(
			"AVAILABLE NETWORK INTERFACES",
		),
	)

	fmt.Println()

	for i, subnet := range subnets {
		defaultText := ""

		if subnet.IsDefault {
			defaultText = dimStyle.Render(
				"  DEFAULT ROUTE",
			)
		}

		fmt.Printf(
			"  %s %-18s %-18s %s\n",
			vlanStyle.Render(
				fmt.Sprintf("[%d]", i),
			),
			ipStyle.Render(subnet.Interface),
			subnet.Network.String(),
			defaultText,
		)
	}

	fmt.Println()

	networkOptions := make(
		[]huh.Option[int],
		0,
		len(subnets),
	)

	for i, subnet := range subnets {
		label := fmt.Sprintf(
			"%-18s %-18s",
			subnet.Interface,
			subnet.Network.String(),
		)

		if subnet.IsDefault {
			label += "  [DEFAULT ROUTE]"
		}

		networkOptions = append(
			networkOptions,
			huh.NewOption(
				label,
				i,
			),
		)
	}

	var networkIndex int

	err := huh.NewSelect[int]().
		Title("Select network interface").
		Description(
			"↑/↓ navigate • Enter select",
		).
		Options(networkOptions...).
		Height(minInt(10, len(networkOptions))).
		Value(&networkIndex).
		Run()

	if err != nil {
		fmt.Println(
			errorStyle.Render(
				"Error: "+err.Error(),
			),
		)
		return
	}

	networks := []Subnet{
		subnets[networkIndex],
	}

	// ------------------------------------------------------------
	// STEP 2 — SELECT VLANs
	// ------------------------------------------------------------

	vlanOptions := make(
		[]huh.Option[int],
		0,
		4095,
	)

	for vlan := 0; vlan <= 255; vlan++ {
		networkIP := net.IPv4(
			192,
			168,
			byte(vlan),
			0,
		).To4()

		label := fmt.Sprintf(
			"VLAN %-4d  %s/24",
			vlan,
			networkIP.String(),
		)

		vlanOptions = append(
			vlanOptions,
			huh.NewOption(label, vlan),
		)
	}

	var selectedVLANs []int

	err = huh.NewMultiSelect[int]().
		Title("Select VLANs to scan").
		Description(
			"↑/↓ navigate • Space select • Enter scan • / filter",
		).
		Options(vlanOptions...).
		Height(15).
		Value(&selectedVLANs).
		Run()

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	if len(selectedVLANs) == 0 {
		fmt.Println("No VLANs selected.")
		return
	}

	selected, err := buildVLANSubnets(
		networks,
		selectedVLANs,
	)

	if err != nil {
		fmt.Println("Error:", err)
		return
	}

	// ------------------------------------------------------------
	// STEP 3 — SCAN
	// ------------------------------------------------------------

	results := runScanUI(selected)

	// ------------------------------------------------------------
	// STEP 4 — FINAL RESULT
	// ------------------------------------------------------------

	if len(results) == 0 {
		fmt.Println()
		fmt.Println("No devices/services found.")
		return
	}

	sortResults(results)

	printFinalResults(results)

}


func buildVLANSubnets(
	networks []Subnet,
	vlans []int,
) ([]Subnet, error) {
	if len(networks) == 0 {
		return nil, fmt.Errorf(
			"no network interface selected",
		)
	}

	interfaceName := networks[0].Interface

	selected := make(
		[]Subnet,
		0,
		len(vlans),
	)

	seen := make(map[int]bool)

	for _, vlan := range vlans {
		if vlan < 0 || vlan > 255 {
			return nil, fmt.Errorf(
				"VLAN %d cannot be represented by 192.168.%d.0/24",
				vlan,
				vlan,
			)
		}

		if seen[vlan] {
			continue
		}

		seen[vlan] = true

		networkIP := net.IPv4(
			192,
			168,
			byte(vlan),
			0,
		).To4()

		selected = append(
			selected,
			Subnet{
				Interface: interfaceName,

				Network: &net.IPNet{
					IP:   networkIP,
					Mask: net.CIDRMask(24, 32),
				},

				VLAN:      vlan,
				VLANKnown: true,

				IsDefault: false,
			},
		)
	}

	if len(selected) == 0 {
		return nil, fmt.Errorf(
			"no VLANs selected",
		)
	}

	return selected, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}

	return b
}



func selectNetworks(
	input string,
	subnets []Subnet,
) ([]Subnet, error) {
	input = strings.TrimSpace(
		strings.ToLower(input),
	)

	// Empty input means the interface used by the
	// operating system's default route.
	if input == "" {
		var selected []Subnet

		for _, subnet := range subnets {
			if subnet.IsDefault {
				selected = append(
					selected,
					subnet,
				)
			}
		}

		return uniqueSubnets(selected), nil
	}

	if input == "all" {
		return uniqueSubnets(subnets), nil
	}

	parts := strings.Split(input, ",")

	var selected []Subnet

	for _, part := range parts {
		part = strings.TrimSpace(part)

		if part == "" {
			continue
		}

		index, err := strconv.Atoi(part)

		if err != nil {
			return nil, fmt.Errorf(
				"invalid network number %q",
				part,
			)
		}

		if index < 0 || index >= len(subnets) {
			return nil, fmt.Errorf(
				"network %d does not exist",
				index,
			)
		}

		selected = append(
			selected,
			subnets[index],
		)
	}

	return uniqueSubnets(selected), nil
}



func selectVLANs(
	input string,
	networks []Subnet,
) ([]Subnet, error) {
	input = strings.TrimSpace(
		strings.ToLower(input),
	)

	if input == "" {
		return nil, fmt.Errorf(
			"please enter VLAN(s), e.g. 0 or 0,1,3,4",
		)
	}

	var vlans []int

	// "all" means scan VLAN 0 through 255.
	if input == "all" {
		for vlan := 0; vlan <= 255; vlan++ {
			vlans = append(vlans, vlan)
		}
	} else {
		parts := strings.Split(input, ",")

		seen := make(map[int]bool)

		for _, part := range parts {
			part = strings.TrimSpace(part)

			if part == "" {
				continue
			}

			vlan, err := strconv.Atoi(part)

			if err != nil {
				return nil, fmt.Errorf(
					"invalid VLAN %q",
					part,
				)
			}

			// VLAN 0 is intentionally allowed.
			if vlan < 0 || vlan > 4094 {
				return nil, fmt.Errorf(
					"VLAN must be between 0 and 4094",
				)
			}

			if seen[vlan] {
				continue
			}

			seen[vlan] = true
			vlans = append(vlans, vlan)
		}
	}

	var selected []Subnet

	// Use the selected physical interface.
	interfaceName := ""

	if len(networks) > 0 {
		interfaceName = networks[0].Interface
	}

	for _, vlan := range vlans {

		// This scanner maps VLAN ID -> 192.168.<VLAN>.0/24.
		//
		// VLAN 0 -> 192.168.0.0/24
		// VLAN 1 -> 192.168.1.0/24
		// VLAN 3 -> 192.168.3.0/24
		// VLAN 4 -> 192.168.4.0/24

		if vlan > 255 {
			fmt.Printf(
				"Skipping VLAN %d: no 192.168.%d.0/24 mapping\n",
				vlan,
				vlan,
			)
			continue
		}

		networkIP := net.IPv4(
			192,
			168,
			byte(vlan),
			0,
		).To4()

		selected = append(
			selected,
			Subnet{
				Interface: interfaceName,

				Network: &net.IPNet{
					IP: networkIP,
					Mask: net.CIDRMask(24, 32),
				},

				VLAN:      vlan,
				VLANKnown: true,

				IsDefault: false,
			},
		)
	}

	if len(selected) == 0 {
		return nil, fmt.Errorf(
			"no valid VLANs selected",
		)
	}

	return selected, nil
}

func (m scanModel) Update(
	msg tea.Msg,
) (tea.Model, tea.Cmd) {

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.viewport.SetWidth(
			msg.Width - 4,
		)

		m.viewport.SetHeight(
			maxInt(5, msg.Height-10),
		)

		m.progress.SetWidth(
			maxInt(20, msg.Width-20),
		)

	case scanResultMsg:
		m.results = append(
			m.results,
			msg.result,
		)

		// During scanning, always follow the newest device.
		if !m.finished {
			m.cursor = len(m.results) - 1
		}

		m.viewport.SetContent(
			formatScanResults(
				m.results,
				m.cursor,
			),
		)

		if !m.finished {
			m.viewport.GotoBottom()
		}

		return m, nil

	case scanProgressMsg:
		m.done = msg.done
		m.total = msg.total

		if m.total > 0 {
			percent := float64(m.done) /
				float64(m.total)

			cmd := m.progress.SetPercent(
				percent,
			)

			return m, cmd
		}

	case scanDoneMsg:
		m.finished = true

		if len(m.results) > 0 {
			m.cursor = 0
		}

		m.viewport.SetContent(
			formatScanResults(
				m.results,
				m.cursor,
			),
		)

		m.viewport.GotoTop()

		return m, nil

	case scanTickMsg:
		if !m.finished {
			return m, scanTick()
		}

	case tea.KeyPressMsg:
		switch msg.String() {

		case "ctrl+c", "esc":
			return m, tea.Quit

		case "q":
			return m, tea.Quit

		case "up":
			if !m.finished || m.cursor <= 0 {
				break
			}

			m.cursor--

			m.viewport.SetContent(
				formatScanResults(
					m.results,
					m.cursor,
				),
			)

			// Keep the selected row visible.
			// Moving up: scroll toward the top.
			m.viewport.GotoTop()

		case "down":
			if !m.finished ||
				m.cursor >= len(m.results)-1 {
				break
			}

			m.cursor++

			m.viewport.SetContent(
				formatScanResults(
					m.results,
					m.cursor,
				),
			)

			// Moving down: scroll toward the bottom.
			m.viewport.GotoBottom()

		case "home":
			if !m.finished || len(m.results) == 0 {
				break
			}

			m.cursor = 0

			m.viewport.SetContent(
				formatScanResults(
					m.results,
					m.cursor,
				),
			)

			m.viewport.GotoTop()

		case "end":
			if !m.finished || len(m.results) == 0 {
				break
			}

			m.cursor = len(m.results) - 1

			m.viewport.SetContent(
				formatScanResults(
					m.results,
					m.cursor,
				),
			)

			m.viewport.GotoBottom()

		case "enter":
			if !m.finished ||
				len(m.results) == 0 {
				break
			}

			url := resultURL(
				m.results[m.cursor],
			)

			if url == "" {
				break
			}

			if err := openInBrowser(url); err != nil {
				fmt.Println(
					errorStyle.Render(
						"Could not open browser: " +
							err.Error(),
					),
				)
			}
		}
	}

	var cmd tea.Cmd

	m.viewport, cmd = m.viewport.Update(msg)

	return m, cmd
}

func (m scanModel) View() tea.View {
	percent := 0.0

	if m.total > 0 {
		percent = float64(m.done) /
			float64(m.total)
	}

	var status string

	if m.finished {
		status = completeStyle.Render(
			fmt.Sprintf(
				"✓ Scan complete — %d devices found • %d / %d addresses",
				len(m.results),
				m.done,
				m.total,
			),
		)
	} else {
		status = statusStyle.Render(
			fmt.Sprintf(
				"Scanning  %d / %d addresses",
				m.done,
				m.total,
			),
		)
	}

	percentage := progressLabelStyle.Render(
		fmt.Sprintf(
			"%.1f%%",
			percent*100,
		),
	)

	header := titleStyle.Render(
		"◈ VLAN HTTP/HTTPS DEVICE SCANNER",
	)

	var help string

	if m.finished {
		help = helpStyle.Render(
			"↑/↓ select device • Enter open in browser • PgUp/PgDn • q quit",
		)
	} else {
		help = helpStyle.Render(
			"Scanning... • ↑/↓ scroll • PgUp/PgDn • q stop",
		)
	}
	results := resultPanelStyle.Render(
		m.viewport.View(),
	)

	content := strings.Join(
		[]string{
			header,
			status + "  " + percentage,
			m.progress.View(),
			"",
			results,
			"",
			help,
		},
		"\n",
	)

	view := tea.NewView(content)
	view.AltScreen = true

	return view
}


func maxInt(a, b int) int {
	if a > b {
		return a
	}

	return b
}


func scanSubnets(
	subnets []Subnet,
	onResult func(Result),
	onProgress func(done, total int),
) []Result {
	var results []Result

	var mu sync.Mutex
	var wg sync.WaitGroup

	sem := make(chan struct{}, workers)

	total := 0

	for _, subnet := range subnets {
		total += len(
			hostsInSubnet(subnet.Network),
		)
	}

	done := 0

	onProgress(0, total)

	for _, subnet := range subnets {
		ips := hostsInSubnet(
			subnet.Network,
		)

		for _, ip := range ips {
			ip := ip
			subnet := subnet

			wg.Add(1)

			go func() {
				defer wg.Done()

				sem <- struct{}{}
				defer func() {
					<-sem
				}()

				result := scanHost(ip)

				mu.Lock()

				done++

				currentDone := done

				mu.Unlock()

				onProgress(
					currentDone,
					total,
				)

				if result == nil {
					return
				}

				result.Interface = subnet.Interface
				result.VLAN = subnet.VLAN
				result.VLANKnown = subnet.VLANKnown

				mu.Lock()

				results = append(
					results,
					*result,
				)

				mu.Unlock()

				onResult(*result)
			}()
		}
	}

	wg.Wait()

	return results
}


func runScanUI(
	subnets []Subnet,
) []Result {
	total := 0

	for _, subnet := range subnets {
		total += len(
			hostsInSubnet(subnet.Network),
		)
	}

	model := newScanModel(total)

	var finalResults []Result

	program := tea.NewProgram(
		model,
	)

	go func() {
		results := scanSubnets(
			subnets,

			func(result Result) {
				program.Send(
					scanResultMsg{
						result: result,
					},
				)
			},

			func(done, total int) {
				program.Send(
					scanProgressMsg{
						done:  done,
						total: total,
					},
				)
			},
		)

		finalResults = results

		program.Send(
			scanDoneMsg{},
		)
	}()

	_, err := program.Run()

	if err != nil {
		fmt.Println("Scanner UI error:", err)
	}

	return finalResults
}

func sortResults(results []Result) {
	sort.Slice(
		results,
		func(i, j int) bool {
			if results[i].Interface !=
				results[j].Interface {
				return results[i].Interface <
					results[j].Interface
			}

			if results[i].VLAN !=
				results[j].VLAN {
				return results[i].VLAN <
					results[j].VLAN
			}

			return ipToUint32(
				net.ParseIP(results[i].IP),
			) <
				ipToUint32(
					net.ParseIP(results[j].IP),
				)
		},
	)
}


func printFinalResults(
	results []Result,
) {
	fmt.Println(
		completeStyle.Render(
			"╭──────────────────────────────────────────────────────────────╮",
		),
	)

	fmt.Println(
		completeStyle.Render(
			"│                         RESULTS                              │",
		),
	)

	fmt.Println(
		completeStyle.Render(
			"╰──────────────────────────────────────────────────────────────╯",
		),
	)

	fmt.Printf(
		"\n%s %s %s %s %s\n",
		dimStyle.Render(
			fmt.Sprintf("%-16s", "INTERFACE"),
		),
		dimStyle.Render(
			fmt.Sprintf("%-16s", "IP"),
		),
		dimStyle.Render(
			fmt.Sprintf("%-8s", "VLAN"),
		),
		httpStyle.Render(
			fmt.Sprintf("%-30s", "HTTP"),
		),
		httpsStyle.Render(
			fmt.Sprintf("%-30s", "HTTPS"),
		),
	)

	fmt.Println(
		strings.Repeat("-", 110),
	)

	for _, r := range results {
		httpLinks := "-"
		httpsLinks := "-"

		if len(r.HTTPPorts) > 0 {
			var links []string

			for _, port := range r.HTTPPorts {
				links = append(
					links,
					fmt.Sprintf(
						"http://%s:%d",
						r.IP,
						port,
					),
				)
			}

			httpLinks = strings.Join(
				links,
				", ",
			)
		}

		if len(r.HTTPSPorts) > 0 {
			var links []string

			for _, port := range r.HTTPSPorts {
				links = append(
					links,
					fmt.Sprintf(
						"https://%s:%d",
						r.IP,
						port,
					),
				)
			}

			httpsLinks = strings.Join(
				links,
				", ",
			)
		}

		fmt.Printf(
			"%-16s %-16s VLAN %-4d %-30s %-30s\n",
			r.Interface,
			r.IP,
			r.VLAN,
			httpLinks,
			httpsLinks,
		)
	}

	fmt.Println()
}

func scanHost(ip string) *Result {
	result := &Result{
		IP: ip,
	}

	// ------------------------------------------------------------
	// FAST TCP discovery
	// ------------------------------------------------------------

	for _, service := range tcpPorts {
		if tcpProbe(ip, service.Port) {
			result.Services = append(
				result.Services,
				service,
			)
		}
	}

	// Nothing open.
	if len(result.Services) == 0 {
		return nil
	}

	// ------------------------------------------------------------
	// HTTP/HTTPS validation ONLY on ports that are actually open.
	// ------------------------------------------------------------

	for _, service := range result.Services {

		if service.PortIsHTTP {
			url := fmt.Sprintf(
				"http://%s:%d",
				ip,
				service.Port,
			)

			if probe(httpClient, url) {
				result.HTTPPorts = append(
					result.HTTPPorts,
					service.Port,
				)
			}
		}

		if service.PortIsHTTPS {
			url := fmt.Sprintf(
				"https://%s:%d",
				ip,
				service.Port,
			)

			if probe(httpsClient, url) {
				result.HTTPSPorts = append(
					result.HTTPSPorts,
					service.Port,
				)
			}
		}
	}

	return result
}


func tcpProbe(ip string, port int) bool {
	address := net.JoinHostPort(
		ip,
		strconv.Itoa(port),
	)

	conn, err := net.DialTimeout(
		"tcp",
		address,
		tcpTimeout,
	)

	if err != nil {
		return false
	}

	conn.Close()

	return true
}

// discoverSubnets finds IPv4 networks available on the machine.
//
// Linux VLAN interfaces normally look like:
//
//   eth0.1
//   eth0.3
//   eth0.4
//
// The suffix is interpreted as the VLAN ID.
//
// A normal interface without ".<id>" is treated as VLAN 1.
func discoverSubnets() []Subnet {
	interfaces, err := net.Interfaces()

	if err != nil {
		fmt.Println(
			"Could not enumerate interfaces:",
			err,
		)

		return nil
	}

	defaultIP := getDefaultRouteIP()

	var result []Subnet

	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}

		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()

		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ip, network := parseIPv4Network(addr)

			if ip == nil || network == nil {
				continue
			}

			if ip.IsLinkLocalUnicast() {
				continue
			}

			isDefault := defaultIP != nil &&
				ip.Equal(defaultIP)

			result = append(
				result,
				Subnet{
					Interface: iface.Name,
					Network:   network,

					// VLAN is selected manually by the user.
					VLAN:      0,
					VLANKnown: false,

					IsDefault: isDefault,
				},
			)
		}
	}

	return uniqueSubnets(result)
}


func getDefaultRouteIP() net.IP {
	conn, err := net.DialTimeout(
		"udp",
		"8.8.8.8:53",
		500*time.Millisecond,
	)

	if err != nil {
		return nil
	}

	defer conn.Close()

	localAddr, ok := conn.LocalAddr().(*net.UDPAddr)

	if !ok {
		return nil
	}

	return localAddr.IP.To4()
}

func parseIPv4Network(addr net.Addr) (net.IP, *net.IPNet) {
	switch v := addr.(type) {
	case *net.IPNet:
		ip := v.IP.To4()

		if ip == nil {
			return nil, nil
		}

		mask := v.Mask

		network := &net.IPNet{
			IP:   ip.Mask(mask),
			Mask: mask,
		}

		return ip, network

	case *net.IPAddr:
		ip := v.IP.To4()

		if ip == nil {
			return nil, nil
		}

		// /32 if no network information exists.
		return ip, &net.IPNet{
			IP:   ip,
			Mask: net.CIDRMask(32, 32),
		}
	}

	return nil, nil
}

func formatScanResults(
	results []Result,
	cursor int,
) string {
	if len(results) == 0 {
		return dimStyle.Render(
			"Waiting for devices...",
		)
	}

	var b strings.Builder

	for i, r := range results {
		vlan := "?"

		if r.VLANKnown {
			vlan = strconv.Itoa(r.VLAN)
		}

		selected := i == cursor

		cursorText := "  "

		if selected {
			cursorText = cursorStyle.Render("> ")
		}

		row := strings.Builder{}

		row.WriteString(cursorText)

		row.WriteString(
			vlanStyle.Render(
				fmt.Sprintf(
					"VLAN %-4s",
					vlan,
				),
			),
		)

		row.WriteString("  ")

		row.WriteString(
			ipStyle.Render(
				fmt.Sprintf(
					"%-15s",
					r.IP,
				),
			),
		)

		// --------------------------------------------------------
		// HTTP
		// --------------------------------------------------------

		if len(r.HTTPPorts) > 0 {
			row.WriteString(" ")

			row.WriteString(
				httpStyle.Render("HTTP:"),
			)

			for _, port := range r.HTTPPorts {
				url := fmt.Sprintf(
					"http://%s:%d",
					r.IP,
					port,
				)

				if selected {
					row.WriteString(" ")

					row.WriteString(
						selectedLinkStyle.Render(
							fmt.Sprintf(
								"[ %s ]",
								url,
							),
						),
					)
				} else {
					row.WriteString(" ")

					row.WriteString(
						linkStyle.Render(url),
					)
				}
			}
		}

		// --------------------------------------------------------
		// HTTPS
		// --------------------------------------------------------

		if len(r.HTTPSPorts) > 0 {
			row.WriteString(" ")

			row.WriteString(
				httpsStyle.Render("HTTPS:"),
			)

			for _, port := range r.HTTPSPorts {
				url := fmt.Sprintf(
					"https://%s:%d",
					r.IP,
					port,
				)

				if selected {
					row.WriteString(" ")

					row.WriteString(
						selectedLinkStyle.Render(
							fmt.Sprintf(
								"[ %s ]",
								url,
							),
						),
					)
				} else {
					row.WriteString(" ")

					row.WriteString(
						linkStyle.Render(url),
					)
				}
			}
		}

		// --------------------------------------------------------
		// OTHER SERVICES
		// --------------------------------------------------------

		if len(r.Services) > 0 {
			row.WriteString(" ")

			row.WriteString(
				serviceStyle.Render("SERVICES:"),
			)

			for _, service := range r.Services {
				row.WriteString(
					serviceStyle.Render(
						fmt.Sprintf(
							" %s:%d",
							service.Name,
							service.Port,
						),
					),
				)
			}
		}

		if selected {
			b.WriteString(
				selectedRowStyle.Render(
					row.String(),
				),
			)
		} else {
			b.WriteString(row.String())
		}

		b.WriteByte('\n')
	}

	return b.String()
}

func printSubnets(subnets []Subnet) {
	fmt.Println("Detected networks:")
	fmt.Println()

	for i, subnet := range subnets {
		vlanText := "VLAN ?"

		if subnet.VLANKnown {
			vlanText = fmt.Sprintf(
				"VLAN %d",
				subnet.VLAN,
			)
		}

		defaultText := ""

		if subnet.IsDefault {
			defaultText = "  <-- INTERNET / DEFAULT ROUTE"
		}

		fmt.Printf(
			"[%d] %-8s %-18s %s%s\n",
			i,
			vlanText,
			subnet.Interface,
			subnet.Network.String(),
			defaultText,
		)
	}
}


func printNetwork(subnet Subnet) {
	vlanText := "VLAN ?"

	if subnet.VLANKnown {
		vlanText = fmt.Sprintf(
			"VLAN %d",
			subnet.VLAN,
		)
	}

	defaultText := ""

	if subnet.IsDefault {
		defaultText = " [INTERNET]"
	}

	fmt.Printf(
		"  %-10s %-18s %s%s\n",
		vlanText,
		subnet.Interface,
		subnet.Network.String(),
		defaultText,
	)
}

func uniqueSubnets(
	subnets []Subnet,
) []Subnet {
	seen := make(map[string]bool)

	var result []Subnet

	for _, subnet := range subnets {
		key := fmt.Sprintf(
			"%s-%s",
			subnet.Interface,
			subnet.Network.String(),
		)

		if seen[key] {
			continue
		}

		seen[key] = true

		result = append(
			result,
			subnet,
		)
	}

	return result
}

func probe(client *http.Client, url string) bool {
	req, err := http.NewRequest(
		http.MethodHead,
		url,
		nil,
	)

	if err != nil {
		return false
	}

	req.Header.Set(
		"User-Agent",
		"Apex-VLAN-Scanner/1.0",
	)

	resp, err := client.Do(req)

	if err == nil {
		defer resp.Body.Close()

		// Any HTTP response means the port is speaking HTTP.
		return true
	}

	// Some CCTV devices don't implement HEAD.
	// Fall back to GET.
	req, err = http.NewRequest(
		http.MethodGet,
		url,
		nil,
	)

	if err != nil {
		return false
	}

	req.Header.Set(
		"User-Agent",
		"Apex-VLAN-Scanner/1.0",
	)

	resp, err = client.Do(req)

	if err != nil {
		return false
	}

	defer resp.Body.Close()

	return true
}

func resultURL(r Result) string {
	if len(r.HTTPPorts) > 0 {
		return fmt.Sprintf(
			"http://%s:%d",
			r.IP,
			r.HTTPPorts[0],
		)
	}

	if len(r.HTTPSPorts) > 0 {
		return fmt.Sprintf(
			"https://%s:%d",
			r.IP,
			r.HTTPSPorts[0],
		)
	}

	return ""
}

func openInBrowser(url string) error {
	if url == "" {
		return fmt.Errorf("no browser URL available")
	}

	switch runtime.GOOS {
	case "windows":
		return exec.Command(
			"cmd",
			"/c",
			"start",
			"",
			url,
		).Start()

	case "darwin":
		return exec.Command(
			"open",
			url,
		).Start()

	default:
		return exec.Command(
			"xdg-open",
			url,
		).Start()
	}
}

func serviceLink(
	ip string,
	service ServicePort,
) string {
	if service.PortIsHTTP {
		return fmt.Sprintf(
			"http://%s:%d",
			ip,
			service.Port,
		)
	}

	if service.PortIsHTTPS {
		return fmt.Sprintf(
			"https://%s:%d",
			ip,
			service.Port,
		)
	}

	return ""
}

func hostsInSubnet(network *net.IPNet) []string {
	ip := network.IP.To4()

	if ip == nil {
		return nil
	}

	mask := network.Mask

	ones, bits := mask.Size()

	if bits != 32 {
		return nil
	}

	hostBits := bits - ones

	// Don't accidentally scan enormous networks.
	// /16 = 65,534 addresses.
	if hostBits > 16 {
		fmt.Printf(
			"Skipping %s: subnet is larger than /16\n",
			network.String(),
		)

		return nil
	}

	total := 1 << hostBits

	// Skip network address and broadcast.
	start := ipToUint32(ip) + 1
	end := ipToUint32(ip) + uint32(total) - 1

	var result []string

	for current := start; current < end; current++ {
		result = append(
			result,
			uint32ToIP(current),
		)
	}

	return result
}

func ipToUint32(ip net.IP) uint32 {
	ip = ip.To4()

	if ip == nil {
		return 0
	}

	return uint32(ip[0])<<24 |
		uint32(ip[1])<<16 |
		uint32(ip[2])<<8 |
		uint32(ip[3])
}

func uint32ToIP(value uint32) string {
	return fmt.Sprintf(
		"%d.%d.%d.%d",
		byte(value>>24),
		byte(value>>16),
		byte(value>>8),
		byte(value),
	)
}

// Keep the compiler aware that time is intentionally used
// as part of the scanner configuration.
var _ = time.Second