package dashboard

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type Dashboard struct {
	ID          string         `json:"dashboard_id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	OwnerType   string         `json:"owner_type"`
	OwnerID     string         `json:"owner_id"`
	Layout      map[string]any `json:"layout,omitempty"`
	IsDeleted   bool           `json:"is_deleted"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	Widgets     []Widget       `json:"widgets,omitempty"`
}

type Widget struct {
	ID            string         `json:"widget_id"`
	DashboardID   string         `json:"dashboard_id"`
	Name          string         `json:"name"`
	WidgetType    string         `json:"widget_type"`
	SourceID      string         `json:"source_id,omitempty"`
	TemplateID    string         `json:"template_id,omitempty"`
	Configuration map[string]any `json:"configuration,omitempty"`
	Layout        map[string]any `json:"layout,omitempty"`
	IsDeleted     bool           `json:"is_deleted"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type Store struct {
	mu         sync.RWMutex
	dashboards map[string]*Dashboard
}

type StoreInterface interface {
	Create(d Dashboard) (Dashboard, error)
	List(ownerID string) []Dashboard
	Get(id string) (Dashboard, bool)
	Update(id string, update Dashboard) (Dashboard, bool)
	Delete(id string) bool
	AddWidget(dashboardID string, w Widget) (Widget, error)
	Close() error
}

func NewStore() *Store {
	return &Store{dashboards: make(map[string]*Dashboard)}
}

func (s *Store) Close() error {
	return nil
}

func newID(prefix string) (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return prefix + "-" + hex.EncodeToString(value), nil
}

func (s *Store) Create(d Dashboard) (Dashboard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := newID("dashboard")
	if err != nil {
		return Dashboard{}, err
	}
	now := time.Now().UTC()
	d.ID = id
	d.CreatedAt = now
	d.UpdatedAt = now
	d.IsDeleted = false
	d.Widgets = []Widget{}
	s.dashboards[id] = &d
	return clone(d), nil
}

func (s *Store) List(ownerID string) []Dashboard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Dashboard, 0)
	for _, d := range s.dashboards {
		if d.IsDeleted {
			continue
		}
		if ownerID != "" && d.OwnerID != ownerID {
			continue
		}
		result = append(result, clone(*d))
	}
	return result
}

func (s *Store) Get(id string) (Dashboard, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.dashboards[id]
	if !ok || d.IsDeleted {
		return Dashboard{}, false
	}
	return clone(*d), true
}

func (s *Store) Update(id string, update Dashboard) (Dashboard, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.dashboards[id]
	if !ok || d.IsDeleted {
		return Dashboard{}, false
	}
	d.Name = update.Name
	d.Description = update.Description
	d.Layout = update.Layout
	d.UpdatedAt = time.Now().UTC()
	if update.OwnerType != "" {
		d.OwnerType = update.OwnerType
	}
	if update.OwnerID != "" {
		d.OwnerID = update.OwnerID
	}
	return clone(*d), true
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.dashboards[id]
	if !ok || d.IsDeleted {
		return false
	}
	d.IsDeleted = true
	d.UpdatedAt = time.Now().UTC()
	return true
}

func (s *Store) AddWidget(dashboardID string, w Widget) (Widget, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.dashboards[dashboardID]
	if !ok || d.IsDeleted {
		return Widget{}, fmt.Errorf("dashboard not found")
	}
	id, err := newID("widget")
	if err != nil {
		return Widget{}, err
	}
	now := time.Now().UTC()
	w.ID = id
	w.DashboardID = dashboardID
	w.CreatedAt = now
	w.UpdatedAt = now
	d.Widgets = append(d.Widgets, w)
	d.UpdatedAt = now
	return w, nil
}

func clone(d Dashboard) Dashboard {
	copyDashboard := d
	copyDashboard.Layout = copyMap(d.Layout)
	copyDashboard.Widgets = append([]Widget(nil), d.Widgets...)
	for i := range copyDashboard.Widgets {
		copyDashboard.Widgets[i].Configuration = copyMap(copyDashboard.Widgets[i].Configuration)
		copyDashboard.Widgets[i].Layout = copyMap(copyDashboard.Widgets[i].Layout)
	}
	return copyDashboard
}

func copyMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}
