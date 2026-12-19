// Package teacher is everything the teacher computer does: the device list,
// the lesson, pairing new computers and receiving their screens.
package teacher

import (
	"errors"
	"io/fs"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"derslik/internal/config"
	"derslik/internal/identity"
	"derslik/internal/protocol"
)

var (
	ErrUnknownDevice = errors.New("Cihaz bulunamadı.")
	ErrBadName       = errors.New("Ad 1 ile 64 karakter arasında olmalı.")
	ErrBadOrder      = errors.New("Cihaz listesi bu sırada değişti, yeniden deneyin.")
)

// Device is one paired student computer. The slice order is the grid order.
type Device struct {
	Fingerprint identity.Fingerprint `json:"fingerprint"`
	Name        string               `json:"name"`
	// Hostname is the name the student program gives: since 0.6 the user
	// logged in there, not the computer.
	Hostname string     `json:"hostname"`
	PairedAt time.Time  `json:"pairedAt"`
	Address  netip.Addr `json:"address,omitzero"` // of the last connection
	SeenAt   time.Time  `json:"seenAt,omitzero"`  // last connected
}

// Store is the saved device list. Every change reaches the disk before it
// becomes visible.
type Store struct {
	path    string
	mu      sync.RWMutex
	devices []Device
}

func OpenStore(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "devices.json")}
	if err := config.ReadJSON(s.path, &s.devices); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, d := range s.devices {
		if d.Fingerprint.IsZero() {
			return nil, errors.New("devices.json bozuk: boş parmak izi")
		}
	}
	return s, nil
}

func (s *Store) List() []Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.devices)
}

func (s *Store) Get(fp identity.Fingerprint) (Device, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if i := index(s.devices, fp); i >= 0 {
		return s.devices[i], true
	}
	return Device{}, false
}

// Has is the pairing check of every session handshake.
func (s *Store) Has(fp identity.Fingerprint) bool { _, ok := s.Get(fp); return ok }

func index(list []Device, fp identity.Fingerprint) int {
	return slices.IndexFunc(list, func(d Device) bool { return d.Fingerprint == fp })
}

func (s *Store) change(edit func([]Device) ([]Device, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := edit(slices.Clone(s.devices))
	if err != nil {
		return err
	}
	if err := config.WriteJSON(s.path, next); err != nil {
		return err
	}
	s.devices = next
	return nil
}

// Add appends a device. Pairing a known computer again keeps its name and place.
func (s *Store) Add(fp identity.Fingerprint, hostname string) (Device, error) {
	var d Device
	err := s.change(func(list []Device) ([]Device, error) {
		d = Device{Fingerprint: fp, Name: hostname, Hostname: hostname, PairedAt: time.Now().UTC()}
		if i := index(list, fp); i >= 0 {
			d.Name, d.Address, d.SeenAt = list[i].Name, list[i].Address, list[i].SeenAt
			list[i] = d
			return list, nil
		}
		return append(list, d), nil
	})
	return d, err
}

// Seen notes a connection, or its end when hostname is empty. A name the
// teacher never changed follows the student's.
func (s *Store) Seen(fp identity.Fingerprint, hostname string, addr netip.Addr, at time.Time) error {
	return s.change(func(list []Device) ([]Device, error) {
		i := index(list, fp)
		if i < 0 {
			return nil, ErrUnknownDevice
		}
		d := &list[i]
		if hostname != "" && hostname != d.Hostname {
			if d.Name == d.Hostname {
				d.Name = hostname
			}
			d.Hostname = hostname
		}
		if addr.IsValid() {
			d.Address = addr
		}
		d.SeenAt = at.UTC()
		return list, nil
	})
}

func (s *Store) Rename(fp identity.Fingerprint, name string) error {
	name = strings.TrimSpace(name)
	if !protocol.ValidName(name) {
		return ErrBadName
	}
	return s.change(func(list []Device) ([]Device, error) {
		i := index(list, fp)
		if i < 0 {
			return nil, ErrUnknownDevice
		}
		list[i].Name = name
		return list, nil
	})
}

func (s *Store) Remove(fp identity.Fingerprint) (Device, error) {
	var d Device
	err := s.change(func(list []Device) ([]Device, error) {
		i := index(list, fp)
		if i < 0 {
			return nil, ErrUnknownDevice
		}
		d = list[i]
		return slices.Delete(list, i, i+1), nil
	})
	return d, err
}

// Reorder takes every device exactly once, in the new order.
func (s *Store) Reorder(order []identity.Fingerprint) error {
	return s.change(func(list []Device) ([]Device, error) {
		if len(order) != len(list) {
			return nil, ErrBadOrder
		}
		next := make([]Device, 0, len(list))
		for _, fp := range order {
			i := index(list, fp)
			if i < 0 || index(next, fp) >= 0 {
				return nil, ErrBadOrder
			}
			next = append(next, list[i])
		}
		return next, nil
	})
}
