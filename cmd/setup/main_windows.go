// Command setup is SinifKurulum.exe. Built without a payload it is kaldir.exe,
// the uninstaller.
package main

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"runtime"

	"golang.org/x/sys/windows"

	"derslik/internal/config"
	"derslik/internal/setup"
)

//go:embed all:payload
var embedded embed.FS

// Exit codes for silent installs.
const (
	exitFailed = 1
	exitUsage  = 2
	exitRole   = 3 // installed with the other role
)

var errCancelled = errors.New("vazgeçildi")

func main() {
	runtime.LockOSThread() // dialogs
	args, err := setup.ParseArgs(os.Args[1:])
	if err != nil {
		fail(args, err, exitUsage)
	}
	payload, err := fs.Sub(embedded, "payload")
	if err != nil {
		fail(args, err, exitFailed)
	}
	s, err := setup.New(payload)
	if err != nil {
		fail(args, err, exitFailed)
	}
	if !s.HasProgram() {
		args.Remove = true
	}
	if _, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Global\SinifKurulum`)); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		fail(args, errors.New("Kurulum zaten açık."), exitFailed)
	}
	if err := args.Check(s.Installed()); err != nil {
		code := exitUsage
		if errors.Is(err, setup.ErrRole) {
			code = exitRole
		}
		fail(args, err, code)
	}
	if args.Silent {
		err = silent(s, args)
	} else {
		err = interactive(s, args)
	}
	if err != nil {
		fail(args, err, exitFailed)
	}
	writeResult(args, nil)
	// After the result, so that the program opened again finds it.
	if args.Reopen && s.Installed().Role == config.RoleTeacher {
		s.Reopen()
	}
}

// writeResult tells the update task's student program how it went.
func writeResult(args setup.Args, err error) {
	if args.Result != "" {
		setup.WriteResult(args.Result, config.Version, err)
	}
}

func fail(args setup.Args, err error, code int) {
	writeResult(args, err)
	if !args.Silent && !errors.Is(err, errCancelled) {
		show(dialog{icon: iconError, title: "İşlem tamamlanamadı", text: err.Error(), common: buttonClose})
	}
	os.Exit(code)
}

func silent(s *setup.Setup, args setup.Args) error {
	if args.Remove {
		return s.Uninstall(args.Purge)
	}
	role := s.Installed().Role
	if role == "" {
		role = args.Role
	}
	if role == "" {
		return errors.New("Sessiz ilk kurulumda /ROLE gerekir.")
	}
	return s.Install(role, args.Image)
}

const (
	pickTeacher = 101 + iota
	pickStudent
	pickUpdate
	pickRemove
	pickKeep
	pickPurge
)

func interactive(s *setup.Setup, args setup.Args) error {
	now := s.Installed()
	if args.Remove {
		return remove(s, args)
	}
	if now.Role != "" {
		version := ""
		if now.Version != "" {
			version = ", sürüm " + now.Version
		}
		switch show(dialog{title: "Sınıf bu bilgisayarda kurulu",
			text: "Kurulu olan: " + setup.RoleName(now.Role) + version + ".\nRolü değiştirmek için önce kaldırın, sonra yeniden kurun.",
			buttons: []button{
				{pickUpdate, config.Version + " sürümüne güncelle\nRol, kimlik ve eşleşmeler korunur. Açık program kapatılır."},
				{pickRemove, "Programı kaldır"},
			}, common: buttonCancel}) {
		case pickUpdate:
			return install(s, now.Role, false, true)
		case pickRemove:
			return remove(s, args)
		}
		return errCancelled
	}
	role := args.Role
	if role == "" {
		switch show(dialog{title: "Bu bilgisayar kimin?",
			text: "Seçim sonradan değiştirilemez. Değiştirmek için programı kaldırıp yeniden kurmanız gerekir.",
			buttons: []button{
				{pickTeacher, "Öğretmen bilgisayarı\nSınıfı buradan izler ve yönetirsiniz."},
				{pickStudent, "Öğrenci bilgisayarı\nÖğretmen bu ekranı ders sırasında izleyebilir ve kontrol edebilir. İzlenirken ekranda uyarı görünür."},
			}, common: buttonCancel}) {
		case pickTeacher:
			role = config.RoleTeacher
		case pickStudent:
			role = config.RoleStudent
		default:
			return errCancelled
		}
	}
	return install(s, role, args.Image, false)
}

func install(s *setup.Setup, role config.Role, image, update bool) error {
	title := "Kuruluyor"
	if update {
		title = "Güncelleniyor"
	}
	if err := progress(title, "Bu birkaç dakika sürebilir.", func() error { return s.Install(role, image) }); err != nil {
		return err
	}
	d := dialog{icon: iconInfo, title: "Kurulum tamamlandı", common: buttonClose}
	open := true
	switch {
	case update:
		d.title = "Güncelleme tamamlandı"
		d.text = "Rol, kimlik ve eşleşmeler korundu."
		open = role == config.RoleTeacher
	case role == config.RoleTeacher:
		d.text = "Bu pencereyi kapatınca program açılır. Daha sonra masaüstündeki “Sınıf” simgesini kullanın."
	case image:
		open = false
		d.text = "Bu bilgisayarın imajını alabilirsiniz. Kopyalanan her bilgisayarda Başlat menüsünden “Öğretmenle eşleştir”i açıp kimliği oluşturun."
	default:
		d.text = "Bu pencereyi kapatınca eşleştirme penceresi açılır. Öğretmen bilgisayarında “Ağdaki cihazları tara”ya basın."
	}
	show(d)
	if open {
		s.Open(role)
	}
	return nil
}

func remove(s *setup.Setup, args setup.Args) error {
	purge := args.Purge
	if s.KeepsTeacher() && !purge {
		switch show(dialog{icon: iconWarning, title: "Program kaldırılsın mı?",
			text: "Bu bilgisayarda öğretmen kimliği ve cihaz listesi var. Bunlar silinirse ve yedeğiniz yoksa tüm öğrenci bilgisayarlarını yeniden eşleştirmeniz gerekir.",
			buttons: []button{
				{pickKeep, "Programı kaldır, öğretmen verilerini sakla"},
				{pickPurge, "Programı ve öğretmen verilerini sil"},
			}, common: buttonCancel}) {
		case pickKeep:
		case pickPurge:
			purge = true
		default:
			return errCancelled
		}
	} else if show(dialog{icon: iconWarning, title: "Program kaldırılsın mı?",
		text:    "Bu bilgisayarın kimliği ve eşleşmesi de silinir. Yeniden kurarsanız öğretmenle yeniden eşleştirmeniz gerekir.",
		buttons: []button{{pickRemove, "Programı kaldır"}}, common: buttonCancel}) != pickRemove {
		return errCancelled
	}
	if err := progress("Kaldırılıyor", "", func() error { return s.Uninstall(purge) }); err != nil {
		return err
	}
	show(dialog{icon: iconInfo, title: "Program kaldırıldı", common: buttonClose})
	return nil
}
