package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AMap 调用高德 Web 服务接口(地理编码 + 驾车路径规划)。
type AMap struct {
	key    string
	client *http.Client
}

func NewAMap(key string) *AMap {
	return &AMap{
		key:    key,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *AMap) Name() string { return "amap_driving" }

// Drive 查询 origin -> destination 的驾车路径,返回距离(米)和耗时(秒)。
func (a *AMap) Drive(ctx context.Context, origin, dest string) (distanceM, durationS int, err error) {
	query := url.Values{}
	query.Set("origin", origin)
	query.Set("destination", dest)
	query.Set("key", a.key)
	query.Set("extensions", "base")

	var resp struct {
		Status   string `json:"status"`
		Info     string `json:"info"`
		Infocode string `json:"infocode"`
		Route    struct {
			Paths []struct {
				Distance string `json:"distance"`
				Duration string `json:"duration"`
			} `json:"paths"`
		} `json:"route"`
	}
	if err := a.getJSON(ctx, "https://restapi.amap.com/v3/direction/driving?"+query.Encode(), &resp); err != nil {
		return 0, 0, err
	}
	if resp.Status != "1" {
		return 0, 0, fmt.Errorf("高德返回 %s (%s)", resp.Info, resp.Infocode)
	}
	if len(resp.Route.Paths) == 0 {
		return 0, 0, fmt.Errorf("高德未返回路径")
	}

	distanceM, _ = strconv.Atoi(resp.Route.Paths[0].Distance)
	durationS, _ = strconv.Atoi(resp.Route.Paths[0].Duration)
	if distanceM <= 0 || durationS <= 0 {
		return 0, 0, fmt.Errorf("高德返回无效的距离或耗时")
	}
	return distanceM, durationS, nil
}

// Geocode 把地点名转成经纬度。
func (a *AMap) Geocode(ctx context.Context, address, city string) (lng, lat float64, err error) {
	query := url.Values{}
	query.Set("address", address)
	query.Set("city", city)
	query.Set("key", a.key)

	var resp struct {
		Status   string `json:"status"`
		Info     string `json:"info"`
		Infocode string `json:"infocode"`
		Geocodes []struct {
			Location string `json:"location"`
		} `json:"geocodes"`
	}
	if err := a.getJSON(ctx, "https://restapi.amap.com/v3/geocode/geo?"+query.Encode(), &resp); err != nil {
		return 0, 0, err
	}
	if resp.Status != "1" {
		return 0, 0, fmt.Errorf("高德返回 %s (%s)", resp.Info, resp.Infocode)
	}
	if len(resp.Geocodes) == 0 {
		return 0, 0, fmt.Errorf("未找到地址: %s", address)
	}

	parts := strings.Split(resp.Geocodes[0].Location, ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("坐标格式错误: %s", resp.Geocodes[0].Location)
	}
	lng, err = strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0, 0, err
	}
	lat, err = strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return 0, 0, err
	}
	return lng, lat, nil
}

func (a *AMap) getJSON(ctx context.Context, rawURL string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("高德 HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(dst)
}
