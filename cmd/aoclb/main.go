package main

import (
	"log"
	"os"
	"strconv"
	"time"

	"github.com/goccy/go-yaml"
	"uocsclub.net/aoclb/internal/fetcher"
	"uocsclub.net/aoclb/internal/web"

	"github.com/go-co-op/gocron/v2"
	"uocsclub.net/aoclb/internal/database"
)

type ConfigFile struct {
	SessionToken string `yaml:"session_token"`
	Server       struct {
		Port int    `yaml:"port"`
		Host string `yaml:"host"`
	} `yaml:"server"`
	GithubOAuth struct {
		Id          string `yaml:"id"`
		Secret      string `yaml:"secret"`
		RedirectURI string `yaml:"redirect_uri"`
	} `yaml:"github_oauth"`
	RefreshIntervalMinutes int    `yaml:"refresh_interval_minutes"`
	UserAgent              string `yaml:"user_agent"`
	LeaderboardId          int    `yaml:"leaderboard_id"`
	Db                     struct {
		Path       string `yaml:"path"`
		Migrations string `yaml:"migrations"`
	} `yaml:"db"`
	Years []struct {
		Year      int    `yaml:"year"`
		Days      int    `yaml:"days"`
		StartTime string `yaml:"start_time"`
		EndTime   string `yaml:"end_time"`
		Timezone  string `yaml:"timezone"`
		Modifiers []struct {
			Language string `yaml:"language"`
			Modifier int    `yaml:"modifier"`
		} `yaml:"modifiers"`
	} `yaml:"years"`
}

func (c *ConfigFile) ToAOCConfigs() map[int]fetcher.AOCFetcherConfig {
	if c == nil {
		return nil
	}

	output := map[int]fetcher.AOCFetcherConfig{}

	for _, year := range c.Years {
		_, present := output[year.Year]
		if present {
			log.Printf("WARN: Duplicate year config: %d\n", year.Year)
			continue
		}
		entry := fetcher.AOCFetcherConfig{
			SessionCookie: c.SessionToken,
			LeaderboardId: strconv.Itoa(c.LeaderboardId),
			DayCount:      year.Days,
			Year:          year.Year,
			UserAgent:     c.UserAgent,
		}

		loc, err := time.LoadLocation(year.Timezone)
		if err != nil {
			log.Printf("ERR: Invalid timezone: %s\n", year.Timezone)
			continue
		}

		entry.StartTime, err = time.ParseInLocation(time.DateTime, year.StartTime, loc)
		if err != nil {
			log.Printf("ERR: Invalid time format: %s\n", year.StartTime)
			continue
		}

		entry.EndTime, err = time.ParseInLocation(time.DateTime, year.EndTime, loc)
		if err != nil {
			log.Printf("ERR: Invalid time format: %s\n", year.EndTime)
			continue
		}

		output[year.Year] = entry
	}

	return output
}

func ReadConfig(filePath string) (*ConfigFile, error) {
	file, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	output := &ConfigFile{}

	yaml.Unmarshal(file, output)
	if err != nil {
		return nil, err
	}
	return output, nil
}

func main() {
	conf, err := ReadConfig("./config.yml")
	if err != nil {
		log.Println(err)
		os.Exit(1)
	}

	fetcherConfigs := conf.ToAOCConfigs()
	if fetcherConfigs == nil {
		os.Exit(1)
	}

	if len(fetcherConfigs) == 0 {
		log.Fatalln("Missing year entry in config")
	}

	s, err := gocron.NewScheduler()
	if err != nil {
		log.Fatalln("Failed to start scheduler")
	}

	configs := map[int]database.YearConfig{}

	for _, year := range conf.Years {
		for _, modifier := range year.Modifiers {
			if _, exist := configs[year.Year]; !exist {
				configs[year.Year] = database.YearConfig{
					SubmissionStart: fetcherConfigs[year.Year].StartTime,
					SubmissionEnd: fetcherConfigs[year.Year].EndTime,
					Modifiers: database.YearModifiers{},
				}
			}
			configs[year.Year].Modifiers[modifier.Language] = modifier.Modifier
		}

	}

	db, err := database.InitDatabase(conf.Db.Path, conf.Db.Migrations, configs)
	if err != nil {
		log.Println(err)
		return
	}

	// ew wtf, go, what were you thinking
	fetchInterval := time.Minute * time.Duration(conf.RefreshIntervalMinutes)
	j, err := s.NewJob(
		gocron.DurationJob(fetchInterval),
		gocron.NewTask(func(db *database.DatabaseInst) {
			now := time.Now()

			for _, yearConfig := range fetcherConfigs {
				// give a lil extra time to fetch the final leaderboard scores
				if now.Before(yearConfig.StartTime) || now.After(yearConfig.EndTime.Add(fetchInterval)) {
					continue
				}

				data, err := fetcher.FetchAOCLeaderboard(&yearConfig)

				if err != nil {
					log.Println(err)
				}

				_, err = db.StoreLeaderboard(data)
				if err != nil {
					log.Println(err)
				}
			}
		},
			db,
		),
	)

	s.Start()
	defer s.Shutdown()
	j.RunNow() // durationjob doesn't run on startup

	years := []*web.ServerYearConfig{}
	for _, year := range conf.Years {
		years = append(years, &web.ServerYearConfig{
			Year:     year.Year,
			DayCount: year.Days,
		})
	}

	serverConfig := web.ServerConfig{
		Port:                    conf.Server.Port,
		Host:                    conf.Server.Host,
		YearConfigs:             years,
		OAuth2GithubClientId:    conf.GithubOAuth.Id,
		OAuth2GithubRedirectURI: conf.GithubOAuth.RedirectURI,
		OAuth2GithubSecret:      conf.GithubOAuth.Secret,
	}

	web.InitServer(serverConfig, db)

	log.Println("Started!")

	for true {
	}

}
