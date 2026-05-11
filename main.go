package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var docStyle = lipgloss.NewStyle().Margin(1, 2)

type TailscaleStatus struct {
	Peer map[string]PeerNode `json:"Peer"`
}

type PeerNode struct {
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Online       bool     `json:"Online"`
}

type item struct {
	title       string
	description string
	ip          string
}

func (i item) Title() string       { return i.title }
func (i item) Description() string { return i.description }
func (i item) FilterValue() string { return i.title }

type model struct {
	list        list.Model
	selectedIP  string
	err         error
	initialized bool
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch keypress := msg.String(); keypress {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "enter":
			i, ok := m.list.SelectedItem().(item)
			if ok {
				m.selectedIP = i.ip
			}
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		h, v := docStyle.GetFrameSize()
		m.list.SetSize(msg.Width-h, msg.Height-v)
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) View() string {
	if m.err != nil {
		return fmt.Sprintf("\nError: %v\n", m.err)
	}
	if !m.initialized {
		return "\nLoading Tailscale nodes...\n"
	}
	return docStyle.Render(m.list.View())
}

func getNodes() ([]item, error) {
	cmd := exec.Command("tailscale", "status", "--json")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to run tailscale status: %v", err)
	}

	var status TailscaleStatus
	if err := json.Unmarshal(out, &status); err != nil {
		return nil, fmt.Errorf("failed to parse tailscale output: %v", err)
	}

	var items []item
	for _, peer := range status.Peer {
		if peer.Online {
			ip := ""
			if len(peer.TailscaleIPs) > 0 {
				ip = peer.TailscaleIPs[0]
			}
			title := peer.HostName
			if title == "" {
				title = strings.TrimSuffix(peer.DNSName, ".")
			}
			if title == "" {
				title = ip
			}

			items = append(items, item{
				title:       title,
				description: fmt.Sprintf("IP: %s | DNS: %s", ip, peer.DNSName),
				ip:          ip,
			})
		}
	}

	return items, nil
}

func main() {
	nodes, err := getNodes()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(nodes) == 0 {
		fmt.Println("No online Tailscale nodes found.")
		os.Exit(0)
	}

	var listItems []list.Item
	for _, n := range nodes {
		listItems = append(listItems, n)
	}

	m := model{
		list:        list.New(listItems, list.NewDefaultDelegate(), 0, 0),
		initialized: true,
	}
	m.list.Title = "Select Tailscale Node to SSH"

	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}

	if fm, ok := finalModel.(model); ok && fm.selectedIP != "" {
		fmt.Printf("Connecting to root@%s via SSH...\n", fm.selectedIP)

		sshCmd := exec.Command("ssh", "root@"+fm.selectedIP)
		sshCmd.Stdin = os.Stdin
		sshCmd.Stdout = os.Stdout
		sshCmd.Stderr = os.Stderr

		if err := sshCmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "\nSSH session ended with error: %v\n", err)
		}
	}
}
