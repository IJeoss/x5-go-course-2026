package repository

type MemoryRepository struct {
	messages []string
}

func (r *MemoryRepository) Save(message string) {
	r.messages = append(r.messages, message)
}
