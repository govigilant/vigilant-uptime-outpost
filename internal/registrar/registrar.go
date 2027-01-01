package registrar

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"vigilant-uptime-outpost/internal/config"
)

type Registration struct {
	IP        string  `json:"ip"`
	Port      int     `json:"port"`
	Hostname  string  `json:"hostname"`
	Country   string  `json:"country,omitempty"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
}

type RegistrationResponse struct {
	Certificate     string `json:"certificate"`
	PrivateKey      string `json:"private_key"`
	RootCertificate string `json:"root_certificate"`
}

type Registrar struct {
	cfg      *config.Config
	certData *RegistrationResponse
	client   *http.Client
}

func New(cfg *config.Config) *Registrar {
	return &Registrar{
		cfg: cfg,
		client: &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					// The outpost secret is sent to Vigilant, so only skip verification when explicitly asked to.
					InsecureSkipVerify: cfg.SkipTLSVerify,
				},
			},
		},
	}
}

func (r *Registrar) Info() Registration {
	return Registration{
		IP:        r.cfg.IP,
		Port:      r.cfg.Port,
		Hostname:  r.cfg.Hostname,
		Country:   r.cfg.Country,
		Latitude:  r.cfg.Latitude,
		Longitude: r.cfg.Longitude,
	}
}

func (r *Registrar) GetCertificates() *RegistrationResponse {
	return r.certData
}

func (r *Registrar) Register(ctx context.Context) error {
	if r.cfg.VigilantURL == "" {
		log.Println("VIGILANT_URL not set, skipping registration")
		return nil
	}
	log.Printf("registering with Vigilant at %s", r.cfg.VigilantURL)
	url := strings.TrimRight(r.cfg.VigilantURL, "/") + "/api/v1/outposts/register"
	registration := Registration{
		IP:        r.cfg.IP,
		Port:      r.cfg.Port,
		Country:   r.cfg.Country,
		Latitude:  r.cfg.Latitude,
		Longitude: r.cfg.Longitude,
	}
	body, _ := json.Marshal(registration)

	backoff := time.Second
	for {
		log.Printf("attempting to register with Vigilant at %s", url)
		req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Vigilant Bot")
		if r.cfg.OutpostSecret != "" {
			req.Header.Set("Authorization", "Bearer "+r.cfg.OutpostSecret)
		}
		resp, err := r.client.Do(req)
		if err == nil && resp.StatusCode < 300 {
			// Parse the response to get certificates
			var regResp RegistrationResponse
			if err := json.NewDecoder(resp.Body).Decode(&regResp); err != nil {
				resp.Body.Close()
				log.Printf("failed to parse registration response: %v", err)
			} else {
				r.certData = &regResp
				log.Printf("received certificates from Vigilant")
			}
			resp.Body.Close()
			log.Printf("registered with Vigilant at %s", url)
			return nil
		}
		if resp != nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			log.Printf("error registering with Vigilant at %s: %s %s", url, resp.Status, strings.TrimSpace(string(body)))
			if resp.StatusCode == http.StatusUnauthorized {
				log.Printf("Vigilant rejected the outpost secret: OUTPOST_SECRET must match UPTIME_OUTPOST_SECRET in Vigilant")
			}
		} else {
			log.Printf("error registering with Vigilant at %s: %v", url, err)
			var certErr *tls.CertificateVerificationError
			if errors.As(err, &certErr) {
				log.Printf("could not verify Vigilant's TLS certificate, set VIGILANT_SKIP_TLS_VERIFY=true if it uses a self-signed certificate")
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
			if backoff < time.Minute {
				backoff *= 2
			}
		}
	}
}

func (r *Registrar) Unregister(ctx context.Context) error {
	if r.cfg.VigilantURL == "" {
		log.Println("VIGILANT_URL not set, skipping unregistration")
		return nil
	}
	log.Printf("unregistering from Vigilant at %s", r.cfg.VigilantURL)
	url := strings.TrimRight(r.cfg.VigilantURL, "/") + "/api/v1/outposts/unregister"
	body, _ := json.Marshal(Registration{
		IP: r.cfg.IP, Port: r.cfg.Port,
	})

	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Vigilant Bot")
	if r.cfg.OutpostSecret != "" {
		req.Header.Set("Authorization", "Bearer "+r.cfg.OutpostSecret)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		log.Printf("error unregistering from Vigilant at %s: %v", url, err)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Printf("error unregistering from Vigilant at %s: status %s", url, resp.Status)
		return nil
	}
	log.Printf("unregistered from Vigilant at %s", url)
	return nil
}
