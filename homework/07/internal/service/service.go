package service

import (
	"errors"
	"sort"
	"strings"

	"example.com/lesson9practice/internal/model"
)

var ErrEmptyCustomer = errors.New("customer is required")

type Repository interface {
	Create(string) (model.Order, error)
	ByID(int) (model.Order, error)
	List() ([]model.Order, error)
	Cancel(int) (model.Order, error)
}
type Service struct{ repo Repository }

func New(repo Repository) *Service { return &Service{repo: repo} }
func (s *Service) Create(customer string) (model.Order, error) {
	customer = strings.TrimSpace(customer)
	if customer == "" {
		return model.Order{}, ErrEmptyCustomer
	}
	return s.repo.Create(customer)
}
func (s *Service) ByID(id int) (model.Order, error) { return s.repo.ByID(id) }

func (s *Service) List(limit, offset int, status string) ([]model.Order, error) {
	orders, err := s.repo.List()
	if err != nil {
		return nil, err
	}
	if status != "" {
		filtered := make([]model.Order, 0)
		for _, order := range orders {
			if order.Status == status {
				filtered = append(filtered, order)
			}
		}
		orders = filtered
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
	if offset >= len(orders) {
		return []model.Order{}, nil
	}
	end := len(orders) //для предотвращения ovf
	if limit < end-offset {
		end = offset + limit
	}
	return orders[offset:end], nil
}

func (s *Service) Cancel(id int) (model.Order, error) {
	return s.repo.Cancel(id)
}
