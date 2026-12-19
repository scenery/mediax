package models

// Douban
type DoubanCover struct {
	Normal string `json:"normal"`
}

type DoubanDirector struct {
	Name string `json:"name"`
}

// import from file
type DoubanSubject struct {
	Title        string            `json:"title"`
	AltTitle     *string           `json:"book_subtitle"`
	URL          string            `json:"url"`
	PubDate      []string          `json:"pubdate"`
	Directors    *[]DoubanDirector `json:"directors"`
	Author       *[]string         `json:"author"`
	Press        *[]string         `json:"press"`
	CardSubtitle string            `json:"card_subtitle"`
	Intro        *string           `json:"intro"`
	Type         string            `json:"type"`
	Cover        DoubanCover       `json:"pic"`
}

type DoubanDetail struct {
	Comment string `json:"comment"`
	Rating  struct {
		Value int `json:"value"`
	} `json:"rating"`
	Status     string        `json:"status"`
	CreateTime string        `json:"create_time"`
	Subject    DoubanSubject `json:"subject"`
}

type DoubanItem struct {
	Type     string       `json:"type"`
	Status   string       `json:"status"`
	Interest DoubanDetail `json:"interest"`
}

type DoubanJson struct {
	Interest []DoubanItem `json:"interest"`
}

// import from api
type DoubanBookSubject struct {
	Title        string      `json:"title"`
	AltTitle     string      `json:"book_subtitle"`
	PubDate      []string    `json:"pubdate"`
	Author       []string    `json:"author"`
	Press        []string    `json:"press"`
	CardSubtitle string      `json:"card_subtitle"`
	Intro        string      `json:"intro"`
	Type         string      `json:"type"`
	Cover        DoubanCover `json:"pic"`
}

type DoubanMovieSubject struct {
	Title        string           `json:"title"`
	AltTitle     string           `json:"original_title"`
	PubDate      []string         `json:"pubdate"`
	Directors    []DoubanDirector `json:"directors"`
	CardSubtitle string           `json:"card_subtitle"`
	Intro        string           `json:"intro"`
	Type         string           `json:"type"`
	Cover        DoubanCover      `json:"pic"`
}

type DoubanGameSubject struct {
	Title       string      `json:"title"`
	TitleCN     string      `json:"cn_name"`
	ReleaseDate string      `json:"release_date"`
	Developer   []string    `json:"developers"`
	Publisher   []string    `json:"publishers"`
	Intro       string      `json:"intro"`
	Type        string      `json:"type"`
	Cover       DoubanCover `json:"pic"`
}

// Bangumi
type BangumiImage struct {
	Common string `json:"common"`
}

// import from file
type BangumiSubject struct {
	ID           int          `json:"id"`
	Name         string       `json:"name"`
	NameCN       string       `json:"name_cn"`
	ShortSummary string       `json:"short_summary"`
	Date         string       `json:"date"`
	Eps          int          `json:"eps"`
	Images       BangumiImage `json:"images"`
}

type BangumiItem struct {
	UpdatedAt   string         `json:"updated_at"`
	Comment     string         `json:"comment"`
	Subject     BangumiSubject `json:"subject"`
	Rate        int            `json:"rate"`
	Type        int            `json:"type"`
	SubjectID   int            `json:"subject_id"`
	SubjectType int            `json:"subject_type"`
}

type BangumiJson struct {
	Data []BangumiItem `json:"data"`
}

// import from api
type Infobox struct {
	Key   string      `json:"key"`
	Value interface{} `json:"value"`
}

type BangumiTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type BangumiSubjectDetail struct {
	ID       int          `json:"id"`
	Type     int          `json:"type"`
	Name     string       `json:"name"`
	NameCN   string       `json:"name_cn"`
	Summary  string       `json:"summary"`
	Date     string       `json:"date"`
	Images   BangumiImage `json:"images"`
	Infobox  []Infobox    `json:"infobox"`
	Tags     []BangumiTag `json:"tags"`
	MetaTags []string     `json:"meta_tags"`
}

// TMDB
type TMDBGenre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type TMDBCountry struct {
	ISO31661 string `json:"iso_3166_1"`
	Name     string `json:"name"`
}

type TMDBCompany struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type TMDBPerson struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Job  string `json:"job"`
}

type TMDBCredits struct {
	Crew []TMDBPerson `json:"crew"`
}

type TMDBCollection struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type TMDBMovieDetail struct {
	ID                  int             `json:"id"`
	Title               string          `json:"title"`
	OriginalTitle       string          `json:"original_title"`
	Overview            string          `json:"overview"`
	ReleaseDate         string          `json:"release_date"`
	PosterPath          string          `json:"poster_path"`
	Genres              []TMDBGenre     `json:"genres"`
	ProductionCountries []TMDBCountry   `json:"production_countries"`
	ProductionCompanies []TMDBCompany   `json:"production_companies"`
	BelongsToCollection *TMDBCollection `json:"belongs_to_collection"`
	Credits             TMDBCredits     `json:"credits"`
}

type TMDBTVDetail struct {
	ID                  int           `json:"id"`
	Name                string        `json:"name"`
	OriginalName        string        `json:"original_name"`
	Overview            string        `json:"overview"`
	FirstAirDate        string        `json:"first_air_date"`
	PosterPath          string        `json:"poster_path"`
	Genres              []TMDBGenre   `json:"genres"`
	OriginCountry       []string      `json:"origin_country"`
	ProductionCountries []TMDBCountry `json:"production_countries"`
	ProductionCompanies []TMDBCompany `json:"production_companies"`
	CreatedBy           []TMDBPerson  `json:"created_by"`
	Credits             TMDBCredits   `json:"credits"`
}

// NeoDB
type NeoDBLocalizedLabel struct {
	Lang string `json:"lang"`
	Text string `json:"text"`
}

type NeoDBItemDetail struct {
	UUID                 string                `json:"uuid"`
	Category             string                `json:"category"`
	DisplayTitle         string                `json:"display_title"`
	Title                string                `json:"title"`
	Subtitle             *string               `json:"subtitle"`
	OrigTitle            *string               `json:"orig_title"`
	Description          string                `json:"description"`
	Brief                string                `json:"brief"`
	LocalizedTitle       []NeoDBLocalizedLabel `json:"localized_title"`
	LocalizedDescription []NeoDBLocalizedLabel `json:"localized_description"`
	CoverImageURL        *string               `json:"cover_image_url"`
	Tags                 []string              `json:"tags"`
	Genre                []string              `json:"genre"`
	Author               []string              `json:"author"`
	Director             []string              `json:"director"`
	Producer             []string              `json:"producer"`
	Developer            []string              `json:"developer"`
	Publisher            []string              `json:"publisher"`
	PubHouse             *string               `json:"pub_house"`
	Series               *string               `json:"series"`
	Area                 []string              `json:"area"`
	OriginCountry        []string              `json:"origin_country"`
	ReleaseDate          *string               `json:"release_date"`
	PubYear              *int                  `json:"pub_year"`
	PubMonth             *int                  `json:"pub_month"`
	Year                 *int                  `json:"year"`
	ReleaseYear          *int                  `json:"release_year"`
}
