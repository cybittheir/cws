package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var ErrNoAppHost = errors.New("у организации не задан адрес сайта")

var (
	hostLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	errInvalidHost   = settingsError("адрес сайта: только доменное имя без http://, порта и пути, например cs.alpha.example")
)

// HostScope tells what a request host is allowed to serve.
type HostScope int

const (
	ScopeNone       HostScope = iota // the host is not served at all (404)
	ScopeAdmin                       // super admin panel only
	ScopeCompanyApp                  // the workspace of one company, no super admin
	ScopeCompanyAPI                  // reserved for the company API
)

type HostRoute struct {
	Scope     HostScope
	CompanyID int
}

// NormalizeHost validates and lowercases a bare domain name.
func NormalizeHost(raw string) (string, error) {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")

	if host == "" || len(host) > 253 {
		return "", errInvalidHost
	}

	if net.ParseIP(host) != nil {
		return "", settingsError("IP-адрес использовать нельзя: укажите доменное имя")
	}

	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", errInvalidHost
	}

	for _, label := range labels {
		if !hostLabelPattern.MatchString(label) {
			return "", errInvalidHost
		}
	}

	return host, nil
}

// RequestHostname extracts the lowercase hostname from a Host header value.
func RequestHostname(hostHeader string) string {
	value := strings.ToLower(strings.TrimSpace(hostHeader))

	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}

	return strings.TrimSuffix(value, ".")
}

type HostService struct {
	store       repository.Store
	baseURL     func(host string) string
	isAdminHost func(hostname string) bool
}

// NewHostService takes config.Config.PublicBaseURL and config.Config.IsAdminHost.
func NewHostService(
	store repository.Store,
	baseURL func(host string) string,
	isAdminHost func(hostname string) bool,
) *HostService {
	return &HostService{store: store, baseURL: baseURL, isAdminHost: isAdminHost}
}

// Route decides what the Host header of a request may serve. A company
// binding always wins, so the super admin panel never appears on a company
// domain; unbound hosts serve the panel only if they are listed as admin hosts.
func (s *HostService) Route(ctx context.Context, hostHeader string) (HostRoute, error) {
	hostname := RequestHostname(hostHeader)

	found, ok, err := s.store.CompanyHostByName(ctx, hostname)
	if err != nil {
		return HostRoute{}, err
	}

	if ok {
		if found.Kind == domain.HostKindAPI {
			return HostRoute{Scope: ScopeCompanyAPI, CompanyID: found.CompanyID}, nil
		}

		return HostRoute{Scope: ScopeCompanyApp, CompanyID: found.CompanyID}, nil
	}

	if s.isAdminHost != nil && s.isAdminHost(hostname) {
		return HostRoute{Scope: ScopeAdmin}, nil
	}

	return HostRoute{Scope: ScopeNone}, nil
}

func (s *HostService) Hosts(ctx context.Context, companyID int) ([]domain.CompanyHost, error) {
	return s.store.CompanyHosts(ctx, companyID)
}

// SetHost binds (or, with an empty value, unbinds) a host of the given kind.
func (s *HostService) SetHost(ctx context.Context, companyID int, kind, raw string) error {
	if kind != domain.HostKindApp && kind != domain.HostKindAPI {
		return fmt.Errorf("unknown host kind %q", kind)
	}

	host := ""

	if strings.TrimSpace(raw) != "" {
		normalized, err := NormalizeHost(raw)
		if err != nil {
			return err
		}

		if s.isAdminHost != nil && s.isAdminHost(normalized) {
			return settingsError("этот адрес зарезервирован для панели администратора")
		}

		host = normalized
	}

	err := s.store.SetCompanyHost(ctx, companyID, kind, host)
	if errors.Is(err, domain.ErrHostTaken) {
		return settingsError("этот адрес уже закреплён за другой организацией")
	}

	return err
}

// AppBaseURL is the public address used in invitation links.
func (s *HostService) AppBaseURL(ctx context.Context, companyID int) (string, error) {
	hosts, err := s.store.CompanyHosts(ctx, companyID)
	if err != nil {
		return "", err
	}

	for _, host := range hosts {
		if host.Kind == domain.HostKindApp {
			return s.baseURL(host.Host), nil
		}
	}

	return "", ErrNoAppHost
}
