package main

import (
	"errors"
	"example.com/x5-go-course-2026/03/practice"
	"fmt"
)

func main() {
	fmt.Println("1. Успешная отправка")
	email := &practice.EmailNotifier{BaseNotifier: practice.BaseNotifier{Channel: "email"}, Address: "student@mephi.ru"}
	push := &practice.PushNotifier{BaseNotifier: practice.BaseNotifier{Channel: "push"}, DeviceID: "test-device"}
	err := practice.Dispatch([]practice.Notifier{email, push}, "Заказ готов")
	if err != nil {
		fmt.Println("Ошибка:", err)
	} else {
		fmt.Println("Email:", email.Messages)
		fmt.Println("Push:", push.Messages)
	}

	fmt.Println("\n2. Пустое сообщение")

	emailCount := len(email.Messages)
	pushCount := len(push.Messages)

	err = practice.Dispatch([]practice.Notifier{email, push}, "")

	if errors.Is(err, practice.ErrEmptyMessage) {
		fmt.Println("Ошибка пустого сообщения:", err)
	} else {
		fmt.Println("Неожиданный результат:", err)
	}

	fmt.Println("История email не изменилась:", len(email.Messages) == emailCount)
	fmt.Println("История push не изменилась:", len(push.Messages) == pushCount)

	fmt.Println("\n3. Отсутствует DeviceID")

	pushWithoutDevice := &practice.PushNotifier{BaseNotifier: practice.BaseNotifier{Channel: "push"}}

	err = practice.Dispatch([]practice.Notifier{pushWithoutDevice}, "Заказ готов")

	var sendErr *practice.SendError

	if errors.As(err, &sendErr) {
		fmt.Println("Канал:", sendErr.Channel)
		fmt.Println("Причина:", sendErr.Reason)
	} else {
		fmt.Println("Неожиданный результат:", err)
	}

	fmt.Println("\n4. Обработка паники")

	broken := &practice.BrokenNotifier{BaseNotifier: practice.BaseNotifier{Channel: "broken"}}

	workingPush := &practice.PushNotifier{BaseNotifier: practice.BaseNotifier{Channel: "push"}, DeviceID: "device-02"}

	errs := practice.SafeDispatch([]practice.Notifier{broken, workingPush}, "Заказ готов")

	for _, sendErr := range errs {
		if errors.Is(sendErr, practice.ErrNotifierPanic) {
			fmt.Println("Паника перехвачена:", sendErr)
		} else {
			fmt.Println("Ошибка отправки:", sendErr)
		}
	}

	fmt.Println("История push:", workingPush.Messages)
}
