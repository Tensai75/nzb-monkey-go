package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"testing"

	"gopkg.in/ini.v1"
)

func TestEasynewsResponseFieldsProbe(t *testing.T) {
	configPath := os.Getenv("NZB_MONKEY_EASYNEWS_CONFIG")
	if configPath == "" {
		t.Skip("set NZB_MONKEY_EASYNEWS_CONFIG to run the live Easynews probe")
	}
	config, err := ini.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	section := config.Section("EASYNEWS")
	username, password := section.Key("username").String(), section.Key("password").String()
	if username == "" || password == "" {
		t.Skip("Easynews credentials not configured")
	}
	auth := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
	body, _, err := loadURLWithHeaders("https://members.easynews.com/2.0/search/solr-search/?fly=2&pby=25&pno=1&sS=0&st=adv&safeO=0&sb=1&gps=Avatar+2009&s1=dtime&s1d=-&s2=nsubject&s2d=%2B&s3=nrfile&s3d=%2B", map[string]string{"Authorization": "Basic " + auth})
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal("response is not JSON")
	}
	if len(response.Data) == 0 {
		t.Skip("Easynews returned no results")
	}
	var keys []string
	for key, value := range response.Data[0] {
		keys = append(keys, fmt.Sprintf("%s:%d", key, len(value)))
	}
	sort.Strings(keys)
	t.Logf("first result field names and encoded lengths: %v", keys)
	for index, item := range response.Data[:min(3, len(response.Data))] {
		t.Logf("result %d: field 2 matches extension=%t, field 10 matches fn=%t, subject length=%d", index+1, bytes.Equal(item["2"], item["extension"]), bytes.Equal(item["10"], item["fn"]), len(item["subject"]))
	}
}
