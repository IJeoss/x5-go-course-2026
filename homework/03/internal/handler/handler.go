package handler

import (
	"errors"
	"fmt"

	"example.com/x5-go-course-2026/03/internal/notifier"
	"example.com/x5-go-course-2026/03/internal/service"
)

func Run(svc *service.Service, emailAddress, deviceID string) {
	fmt.Println("1. Успешная отправка")

	email := &notifier.EmailNotifier{BaseNotifier: notifier.BaseNotifier{Channel: "email"}, Address: emailAddress}
	push := &notifier.PushNotifier{BaseNotifier: notifier.BaseNotifier{Channel: "push"}, DeviceID: deviceID}

	err := svc.Dispatch([]notifier.Notifier{email, push}, "Заказ готов")
	if err != nil {
		fmt.Println("Ошибка:", err)
	} else {
		fmt.Println("Email:", email.Messages)
		fmt.Println("Push:", push.Messages)
	}

	fmt.Println("\n2. Пустое сообщение")

	emailCount := len(email.Messages)
	pushCount := len(push.Messages)

	err = svc.Dispatch([]notifier.Notifier{email, push}, "")

	if errors.Is(err, notifier.ErrEmptyMessage) {
		fmt.Println("Ошибка пустого сообщения:", err)
	} else {
		fmt.Println("Неожиданный результат:", err)
	}

	fmt.Println("История email не изменилась:", len(email.Messages) == emailCount)
	fmt.Println("История push не изменилась:", len(push.Messages) == pushCount)

	fmt.Println("\n3. Отсутствует DeviceID")

	pushWithoutDevice := &notifier.PushNotifier{BaseNotifier: notifier.BaseNotifier{Channel: "push"}}

	err = svc.Dispatch([]notifier.Notifier{pushWithoutDevice}, "Заказ готов")

	var sendErr *notifier.SendError
	if errors.As(err, &sendErr) {
		fmt.Println("Канал:", sendErr.Channel)
		fmt.Println("Причина:", sendErr.Reason)
	} else {
		fmt.Println("Неожиданный результат:", err)
	}

	fmt.Println("\n4. Обработка паники")

	broken := &notifier.BrokenNotifier{BaseNotifier: notifier.BaseNotifier{Channel: "broken"}}
	workingPush := &notifier.PushNotifier{BaseNotifier: notifier.BaseNotifier{Channel: "push"}, DeviceID: "device-02"}

	errs := svc.SafeDispatch([]notifier.Notifier{broken, workingPush}, "Заказ готов")

	for _, sendErr := range errs {
		if errors.Is(sendErr, notifier.ErrNotifierPanic) {
			fmt.Println("Паника перехвачена:", sendErr)
		} else {
			fmt.Println("Ошибка отправки:", sendErr)
		}
	}

	fmt.Println("История push:", workingPush.Messages)
}
