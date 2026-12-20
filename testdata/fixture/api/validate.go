package api

import "time"

// Color is an enum without a value for "".
type Color string

// Known colors.
const (
	Red  Color = "red"
	Blue Color = "blue"
)

// Tags is a named list.
type Tags []string

// Signup holds validate tags.
type Signup struct {
	Email    string             `json:"email" validate:"required,email"`
	Backup   string             `json:"backup" validate:"omitempty,email,max=40"`
	Name     string             `json:"name" validate:"required,min=2,max=20"`
	Nick     string             `json:"nick,omitempty" validate:"required"`
	Code     string             `json:"code" validate:"len=4,alphanum"`
	Site     string             `json:"site" validate:"omitempty,http_url"`
	Link     string             `json:"link" validate:"omitempty,url"`
	ID       string             `json:"id" validate:"uuid"`
	Host     string             `json:"host" validate:"ip"`
	Paint    string             `json:"paint" validate:"hexcolor|alpha"`
	Kind     string             `json:"kind" validate:"oneof=user admin 'super admin'"`
	Slug     string             `json:"slug" validate:"required,lowercase,startswith=u-,excludes= "`
	NotRoot  string             `json:"not_root" validate:"ne=root"`
	Day      string             `json:"day" validate:"datetime=2006-01-02"`
	Color    Color              `json:"color" validate:"required"`
	Accent   Color              `json:"accent" validate:"omitempty"`
	Age      int                `json:"age" validate:"required,gte=18,lt=130"`
	Count    int                `json:"count" validate:"required"`
	Rating   float64            `json:"rating" validate:"omitempty,gt=0,lte=5"`
	Level    Priority           `json:"level" validate:"required,oneof=1 2"`
	Port     uint               `json:"port" validate:"oneof=80 443"`
	Delay    time.Duration      `json:"delay" validate:"min=1s,max=1m"`
	Accepted bool               `json:"accepted" validate:"required"`
	Phone    *string            `json:"phone" validate:"omitempty,e164"`
	Score    *int               `json:"score" validate:"required,max=10"`
	Roles    []string           `json:"roles" validate:"required,min=1,unique,dive,oneof=a b c"`
	Emails   []string           `json:"emails" validate:"max=2,dive,required,email"`
	Labels   Tags               `json:"labels" validate:"dive,min=2"`
	Limited  Tags               `json:"limited" validate:"max=1"`
	Meta     map[string]string  `json:"meta" validate:"min=1,dive,keys,alpha,endkeys,required"`
	Address  *Location          `json:"address" validate:"required"`
	Previous []*Location        `json:"previous" validate:"dive,required"`
	Aliases  map[string]*Signup `json:"aliases" validate:"omitempty,dive,keys,email,endkeys,required"`
	Password string             `json:"password" validate:"min=8"`
	Confirm  string             `json:"confirm" validate:"eqfield=Password"`
	Custom   string             `json:"custom" validate:"is-cool"`
	Skipped  string             `json:"skipped" validate:"-"`
}

// Location is nested in Signup.
type Location struct {
	City string `json:"city" validate:"required"`
}
