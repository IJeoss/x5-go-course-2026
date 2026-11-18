package service

import "example.com/x5-go-course-2026/03/internal/notifier"

type Repository interface {
	Save(string)
}

type Service struct {
	repo Repository
}

func New(repo Repository) *Service {
	return &Service{repo}
}

func (s *Service) Dispatch(all []notifier.Notifier, message string) error {
	if len(all) == 0 {
		return nil
	}

	if err := notifier.Dispatch(all, message); err != nil {
		return err
	}

	s.repo.Save(message)
	return nil
}

func (s *Service) SafeDispatch(all []notifier.Notifier, message string) []error {
	if len(all) == 0 {
		return nil
	}

	errs := notifier.SafeDispatch(all, message)
	if len(errs) == 0 {
		s.repo.Save(message)
	}

	return errs
}
