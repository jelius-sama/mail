package libmailer

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "strconv"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/internal/model"
    libmailer "github.com/jelius-sama/libmailer/api"
    "golang.org/x/sys/unix"
)

const libmailerCnfPath = "libmailer.config.json"

var configPathFD int

func InitLibmailer() error {
    var err error
    configPathFD, err = unix.MemfdCreate(libmailerCnfPath, 0)
    if err != nil {
        return err
    }

    // Wrap it so we can easily write to it and close it later
    var memFile = os.NewFile(uintptr(configPathFD), libmailerCnfPath)
    defer memFile.Close()

    // Write config data to it
    var config = libmailer.Config{
        Host:     config.AppConfig.SMTP.Endpoint,
        Port:     config.AppConfig.SMTP.Port,
        Username: config.AppConfig.SMTP.Username,
        Password: config.AppConfig.SMTP.Password,
    }

    err = json.NewEncoder(memFile).Encode(config)
    if err != nil {
        return err
    }

    return nil
}

func getNamedAddressOrAddress(address string, name string) string {
    if len(name) != 0 {
        return fmt.Sprintf("%s <%s>", name, address)
    }
    return address
}

func SendMail(mail model.Mail) ([]byte, error) {
    // Construct the virtual path using the file descriptor
    // This points directly to the file descriptor owned exclusively by this process
    var virtualPath = filepath.Join("/", "proc", "self", "fd", strconv.Itoa(configPathFD))

    var cfg, err = libmailer.LoadConfigFromPath(virtualPath)
    if err != nil {
        return nil, err
    }

    var from = getNamedAddressOrAddress(mail.From.Address, mail.From.Name)
    var to = getNamedAddressOrAddress(mail.To.Address, mail.To.Name)

    // FIXME: Support both `Body.HTML` and `Body.Text`, currently libmailer only supports one at a time
    // We are likely to get only one mime type content from the frontend so it is fine for now.
    var body string
    if len(mail.Body.HTML) != 0 {
        body = mail.Body.HTML
    } else {
        body = mail.Body.Text
    }

    var rawEmailBytes = []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\n\r\n%s", from, to, mail.Subject, body))
    return rawEmailBytes, libmailer.SendMail(
        cfg.Host,
        cfg.Port,
        cfg.Username,
        cfg.Password,
        from,
        to,
        mail.Subject,
        body,
        mail.CC,
        mail.BCC,
        mail.Attachment,
    )
}

