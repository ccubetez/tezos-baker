package control

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"baker/internal/account"
	"baker/internal/chain"
	"baker/internal/desktop"
	"baker/internal/install"
)

func (c *Controller) keyDir() string { return filepath.Join(c.home, chain.Current().Name+"-signer") }

// Вызывается под c.mu. Создание ключа не меняет сессию узла, DAL и бейкера.
func (c *Controller) startKey(value string) error {
	if value != "" {
		return errors.New("Создание ключа не принимает параметры")
	}
	if c.s.Ledger.Selected || c.ledgerActiveLocked() || c.s.Wallet.Busy {
		return busy
	}
	if c.s.LocalKey.State == "creating" {
		return nil
	}
	if c.s.LocalKey.State == "ready" || c.s.LocalKey.State == "blocked" {
		return errors.New("В профиле уже есть данные подписанта. Замена ключа отключена")
	}
	if key := account.ReadLocalKey(c.keyDir()); key.State != "none" {
		c.s.LocalKey = key
		return nil
	}
	if !c.installedServices() {
		return errors.New("Установите службы бейкера в разделе «Компьютер»")
	}
	c.s.LocalKey = account.LocalKey{State: "creating", Message: "Проверяем Octez Signer…"}
	c.spawn(func() {
		key := c.makeKey()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.s.LocalKey = key
		if key.State == "ready" {
			c.event("Локальный ключ консенсуса Shadownet доступен. Настройки в сети не менялись.")
		} else if key.Message != "" {
			c.event(key.Message)
		}
	})
	return nil
}

func (c *Controller) keyStep(message string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.s.LocalKey.Message = message
	c.event(message)
}

func keyError(message string) account.LocalKey {
	return account.LocalKey{State: "failed", Message: message}
}

// Вывод системного окна и ошибки процессов не копируем в API или журнал.
func promptFailure(err error) account.LocalKey {
	switch {
	case errors.Is(err, desktop.ErrPasswordCancelled):
		return account.LocalKey{State: "none", Message: "Создание ключа отменено в окне пароля. Файлы ключа не создавались."}
	case errors.Is(err, context.DeadlineExceeded):
		return keyError("K02 · Время ввода пароля истекло. Повторите создание ключа.")
	case err == nil || errors.Is(err, desktop.ErrPasswordEmpty):
		return keyError("K03 · Окно закрылось без ответа. Octez Signer не получил пароль. Повторите ввод.")
	case errors.Is(err, desktop.ErrPasswordProtocol):
		return keyError("K04 · Не удалось распознать ответ окна пароля. Закройте приложение и откройте его снова.")
	default:
		return keyError("K05 · Системное окно пароля завершилось с ошибкой. Попробуйте снова после перезапуска приложения.")
	}
}

func (c *Controller) makeKey() account.LocalKey {
	signer := filepath.Join(c.home, "bin", "octez-signer")
	invalid := keyError("K01 · Не удалось подтвердить подлинность Octez Signer. Проверьте установку служб бейкера.")
	if !install.VerifiedSigner(signer) {
		return invalid
	}
	if c.ctx.Err() != nil {
		return account.LocalKey{State: "none"}
	}
	c.keyStep("Ожидаем ввод и подтверждение пароля в системном окне.")
	prompt, stopPrompt := context.WithTimeout(c.ctx, 5*time.Minute)
	input, err := c.keyPrompt(prompt)
	status := prompt.Err()
	stopPrompt()
	if input != nil {
		defer input.Close()
	}
	if c.ctx.Err() != nil {
		return account.LocalKey{State: "none"}
	}
	if status != nil {
		return promptFailure(status)
	}
	if err != nil || input == nil {
		return promptFailure(err)
	}

	if current := account.ReadLocalKey(c.keyDir()); current.State != "none" {
		return current
	}
	c.keyStep("Пароль подтверждён. Готовим защищённую папку ключа.")
	// Удаляем только новую временную папку. Действующий профиль не открываем для записи.
	tmp, err := os.MkdirTemp(c.home, ".new-"+chain.Current().Name+"-signer-")
	if err != nil {
		return keyError("K06 · Не удалось создать папку ключа. Проверьте права и место на диске.")
	}
	defer os.RemoveAll(tmp)
	// За время диалога исполняемый файл мог измениться.
	if !install.VerifiedSigner(signer) {
		return invalid
	}
	c.keyStep("Octez Signer создаёт зашифрованный ключ консенсуса.")
	run, stop := context.WithTimeout(c.ctx, 45*time.Second)
	defer stop()
	cmd := exec.CommandContext(run, signer, "--base-dir", ".", "gen", "keys", "consensus", "--sig", "ed25519", "--encrypted")
	cmd.Dir = tmp
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + tmp}
	cmd.Stdin = input
	// stdout и stderr подписанта направляются в /dev/null.
	err = cmd.Run()
	if run.Err() == context.DeadlineExceeded {
		return keyError("K07 · Octez Signer не завершил создание ключа за 45 секунд. Повторите попытку.")
	}
	if c.ctx.Err() != nil {
		return account.LocalKey{State: "none"}
	}
	if err != nil {
		if missing := c.requirements(true).Missing; len(missing) > 0 {
			return keyError("K08 · Для запуска Octez Signer нужны библиотеки Homebrew " + strings.Join(missing, ", ") + ".")
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return keyError(fmt.Sprintf("K09 · Octez Signer завершился с кодом %d. Проверьте место на диске и повторите попытку.", exit.ExitCode()))
		}
		return keyError("K10 · Система прервала запуск Octez Signer. Проверьте установку служб бейкера.")
	}
	c.keyStep("Проверяем публичный ключ и сохраняем профиль подписанта.")
	key := account.ReadLocalKey(tmp)
	if key.State != "ready" {
		return keyError("K11 · Не удалось проверить зашифрованный ключ или его публичный адрес. Новый профиль не сохранён.")
	}
	if c.ctx.Err() != nil {
		return account.LocalKey{State: "none"}
	}
	// Исключаем перезапись даже при параллельном создании пустой папки.
	if err := publishKey(tmp, c.keyDir()); err != nil {
		if current := account.ReadLocalKey(c.keyDir()); current.State != "none" {
			return current
		}
		return keyError("K12 · Не удалось сохранить ключ. Проверьте права доступа к локальному профилю.")
	}
	return key
}
