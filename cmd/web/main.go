package main

import (
    "net/http"
    "net/url"
    "os"
    "path/filepath"

    "git.jelius.dev/jelius-sama/mail/internal/config"
    "git.jelius.dev/jelius-sama/mail/util"

    "github.com/jelius-sama/logger"
)

var (
    Environment  string
    Host         string
    AssetCDNHost string
    Version      string
    Port         string
)

func init() {
    var env []config.Env

    var parsedURL, err = url.Parse(AssetCDNHost)
    if err != nil {
        logger.Panic(err)
    }

    var dataDir string = os.Getenv("XDG_DATA_HOME")
    if len(dataDir) == 0 {
        var home, err = os.UserHomeDir()
        if err != nil {
            logger.Panic(err)
        }
        dataDir = filepath.Join(home, ".local", "share", parsedURL.Hostname())
    } else {
        dataDir = filepath.Join(dataDir, parsedURL.Hostname())
    }

    env = append(env,
        config.Env{Key: config.EVEnv.Get().Key, Value: Environment},
        config.Env{Key: config.EVHostname.Get().Key, Value: Host},
        config.Env{Key: config.EVAssetCDNHostname.Get().Key, Value: AssetCDNHost},
        config.Env{Key: config.EVVersion.Get().Key, Value: Version},
        config.Env{Key: config.EVPort.Get().Key, Value: Port},
        config.Env{Key: config.EVDataDir.Get().Key, Value: dataDir},
    )

    config.InitEnv(env)

    logger.Configure(logger.Cnf{
        IsDev: logger.IsDev{
            EnvironmentVariable: new(config.EVEnv.Get().Key),
            ExpectedValue:       new(config.EMDev.String()),
        },
        UseSyslog: os.Getenv(config.EVEnv.Get().Key) != config.EMDev.String(),
    })

    logger.Info("Server Data Directory:", dataDir)

    if err := config.InitAppConfig("accounts.ini"); err != nil {
        logger.Fatal(err)
    }
}

func main() {
    logger.Info("Starting mail server version " + util.ParseInt64ToSemVer(config.AppConfig.Server.Version) + " on http://localhost" + config.EVPort.Get().Value)
    if err := http.ListenAndServe(config.EVPort.Get().Value, Router()); err != nil {
        logger.Fatal("Failed to start web server on http://localhost" + config.EVPort.Get().Value)
    }
}

