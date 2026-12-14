package api

import (
	"context"
	"errors"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/model"
	"os"
	"time"
)

func canAutoRenew(c model.ManagedCertificate) bool {
	return c.Method == "acme-http" || c.Method == "acme-dns" && c.DnsProvider == "cloudflare" && os.Getenv("OPENMILI_CF_DNS_TOKEN") != ""
}
func refreshCertificates(items []model.ManagedCertificate) {
	for i := range items {
		certs.Inspect(&items[i], time.Now())
	}
}
func (s *Server) renewCertificate(ctx context.Context, c model.ManagedCertificate) (model.ManagedCertificate, error) {
	next, err := s.certMgr.RenewContext(ctx, c, s.cfg.ACMEWebroot)
	now := time.Now().UTC().Format(time.RFC3339)
	if err == nil {
		next.LastAttempt = now
		if err = s.store.SaveCertificate(next); err != nil {
			return c, err
		}
		// The panel reads its key pair on every handshake. Only restart the proxy if an inbound uses this certificate.
		nodes, e := s.store.ListNodes()
		err = e
		for _, node := range nodes {
			if node.Credentials.CertID == c.ID && node.Enabled {
				err = s.coreMgr.Reload()
				break
			}
		}
		if err == nil {
			s.store.AppendAuditLog("certificate", "local", "Renew TLS", c.Domain, "ok")
			return next, nil
		}
	}
	c.LastAttempt = now
	c.RenewalError = err.Error()
	if len(c.RenewalError) > 400 {
		c.RenewalError = c.RenewalError[:400]
	}
	s.store.AppendAuditLog("certificate", "local", "Renew TLS", c.Domain, "denied")
	return c, errors.Join(err, s.store.SaveCertificate(c))
}
func (s *Server) RunCertificateRenewals(ctx context.Context) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		items, _ := s.store.ListCertificates()
		for _, entry := range items {
			if ctx.Err() != nil {
				return
			}
			if !entry.AutoRenew {
				continue
			}
			s.certMu.Lock()
			c, e := s.store.GetCertificate(entry.ID)
			certs.Inspect(&c, time.Now())
			last, _ := time.Parse(time.RFC3339, c.LastAttempt)
			if e == nil && c.AutoRenew && !c.Untrusted && c.DaysRemaining <= 20 && time.Since(last) >= 24*time.Hour {
				if _, err := s.renewCertificate(ctx, c); err != nil {
					s.coreMgr.AppendLog("WARN", "certs", "renewal failed for "+c.Domain)
					if cfg, err := s.store.GetSettings(); err == nil && cfg.TgEvents.CertExpiry && s.notifier != nil {
						_ = s.notifier.SendAlert(cfg, "TLS renewal failed", c.Domain)
					}
				}
			}
			s.certMu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
