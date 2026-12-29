package provider

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
)

const (
	adeDevicesPath = "/api/v2/ade-devices"
	hasEnrolled    = `{"errors":[{"title":"Conflict","status":409,"detail":"This device has enrolled."}]}`
)

// adeDeviceServer is an API with the devices of Automated Device Enrollment. Like Iru, it
// refuses to change one that has enrolled.
type adeDeviceServer struct {
	requestLog
	devices  []client.ADEDevice
	queries  []url.Values // of each listing
	pageSize int          // 0 is no limit
}

// adeDevice returns a device that goes to blueprint b1, without other settings.
func adeDevice(id, serialNumber string) client.ADEDevice {
	blueprint, family, result := "b1", "mac", "success"
	return client.ADEDevice{
		ID: id, ADEIntegrationID: "a1", TagIDs: []string{},
		DeviceAssignment:  &client.DeviceAssignment{Mode: "blueprint", BlueprintID: &blueprint},
		Apple:             client.ADEAppleDevice{SerialNumber: serialNumber, Model: "MacBook Air", DeviceFamily: &family},
		EnrollmentProfile: client.ADEEnrollmentProfile{Status: "assigned", LastAssignmentResult: &result},
	}
}

// fullADEDevice returns device e1 with every setting.
func fullADEDevice() client.ADEDevice {
	device := adeDevice("e1", "EXAMPLE001")
	user, tag, item := "u1", "IT-0042", "l1"
	device.UserID, device.AssetTag, device.ADELibraryItemID = &user, &tag, &item
	device.TagIDs = []string{"t1", "t2"}
	return device
}

// enrolled returns device with the settings that iru_device gave it after its enrollment.
func enrolled(device client.ADEDevice) client.ADEDevice {
	id, blueprint, tag := "d1", "b9", "changed"
	device.DeviceID, device.AssetTag, device.TagIDs = &id, &tag, []string{"t9"}
	device.DeviceAssignment = &client.DeviceAssignment{Mode: "blueprint", BlueprintID: &blueprint}
	return device
}

func (s *adeDeviceServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	defer s.Unlock()
	body := s.record(r)
	if r.URL.Path == adeDevicesPath {
		s.queries = append(s.queries, r.URL.Query())
		s.serveList(w, r.URL.Query())
		return
	}
	// Iru finds a device by its ID in any spelling.
	id := strings.TrimPrefix(r.URL.Path, adeDevicesPath+"/")
	i := slices.IndexFunc(s.devices, func(d client.ADEDevice) bool { return strings.EqualFold(d.ID, id) })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPatch {
		if s.devices[i].DeviceID != nil {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(hasEnrolled))
			return
		}
		changeADEDevice(&s.devices[i], body)
	}
	answerData(w, s.devices[i])
}

// changeADEDevice sets the fields that body has. An assignment is replaced whole.
func changeADEDevice(device *client.ADEDevice, body []byte) {
	assignment := device.DeviceAssignment
	device.DeviceAssignment = nil
	_ = json.Unmarshal(body, device)
	if device.DeviceAssignment == nil {
		device.DeviceAssignment = assignment
	}
}

// serveList answers one page of the devices that match query. The cursor is the index of
// the first device of a page.
func (s *adeDeviceServer) serveList(w http.ResponseWriter, query url.Values) {
	matching := []client.ADEDevice{}
	for _, d := range s.devices {
		isEnrolled := strconv.FormatBool(d.DeviceID != nil)
		if matches(query, "ade_integration_id", d.ADEIntegrationID) && matches(query, "is_enrolled", isEnrolled) &&
			matches(query, "apple__serial_number", d.Apple.SerialNumber) {
			matching = append(matching, d)
		}
	}
	start, _ := strconv.Atoi(query.Get("cursor"))
	end := len(matching)
	if s.pageSize > 0 && start+s.pageSize < end {
		end = start + s.pageSize
		w.Header().Set("Link", `<https://iru.example`+adeDevicesPath+`?cursor=`+strconv.Itoa(end)+`>; rel="next"`)
	}
	answerData(w, matching[start:end])
}

func matches(query url.Values, name, value string) bool {
	return !query.Has(name) || query.Get(name) == value
}

func getADEDevice(id string) itemRequest {
	return itemRequest{"GET", adeDevicesPath + "/" + id, ""}
}
func patchADEDevice(id, body string) itemRequest {
	return itemRequest{"PATCH", adeDevicesPath + "/" + id, body}
}
