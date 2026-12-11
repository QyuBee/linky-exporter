package core

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
	"go.bug.st/serial"
)

type LinkyConnector struct {
	Mode      LinkyMode
	Device    string
	BaudRate  int
	FrameSize int
	Parity    serial.Parity
	StopBits  serial.StopBits
}

// Detect serial connection mode
func (connector *LinkyConnector) Detect() error {
	log.Info("Trying to auto detect TIC mode...")

	if connector.trySerial(Standard) {
		log.Info("Standard Mode detected !")
		connector.Mode = Standard
		connector.BaudRate = Standard.BaudRate
		connector.FrameSize = Standard.FrameSize
		connector.Parity = Standard.Parity
		connector.StopBits = Standard.StopBits
		return nil
	} else {
		log.Debug("It's not standard mode !")
	}

	if connector.trySerial(Historical) {
		log.Info("Historical Mode detected !")
		connector.Mode = Historical
		connector.BaudRate = Historical.BaudRate
		connector.FrameSize = Historical.FrameSize
		connector.Parity = Historical.Parity
		connector.StopBits = Historical.StopBits
		return nil
	} else {
		log.Debug("It's not historical mode !")
	}

	return fmt.Errorf("Impossible to auto detect TIC mode !")
}

// Try serial connection and reading
func (connector LinkyConnector) trySerial(mode LinkyMode) bool {
	m := &serial.Mode{BaudRate: mode.BaudRate, DataBits: mode.FrameSize, Parity: mode.Parity, StopBits: mode.StopBits}
	stream, err := serial.Open(connector.Device, m)
	if err != nil {
		return false
	}

	reader := bufio.NewReader(stream)
	regex, _ := regexp.Compile(`^[A-Z0-9\-+]+ +[a-zA-Z0-9 \.\-]+ +.$`)

	log.Debug("Read serial data...")
	for i := 1; i <= 5; i++ {
		bytes, _, _ := reader.ReadLine()
		line := string(bytes)
		log.Debug("Try line ", i, "/5 : ", line)
		if regex.MatchString(line) {
			return true
		} else {
			log.Debug("Regex not match")
		}
	}
	return false
}

// Read serial values
func (connector LinkyConnector) readSerial() ([][]string, error) {
	log.Debug("Read serial with config device:", connector.Device, " baudrate:", connector.BaudRate, " framesize:", connector.FrameSize, " parity:", connector.Parity, " stopbits:", connector.StopBits)
	m := &serial.Mode{BaudRate: connector.BaudRate, DataBits: connector.FrameSize, Parity: connector.Parity, StopBits: connector.StopBits}
	stream, err := serial.Open(connector.Device, m)
	if err != nil {
		return nil, err
	}

	reader := bufio.NewReader(stream)
	started := false
	var lines []string

	log.Debug("Read serial data...")
	for {
		bytes, _, err := reader.ReadLine()
		if err != nil {
			return nil, err
		}

		line := string(bytes)

		// End loop when block ended
		if started && strings.ContainsRune(line, 0x03) {
			stream.Close()
			break
		}

		// Collect data line by line
		if started {
			log.Debug(line)
			lines = append(lines, line)
		}

		// Start reading data when block started
		if strings.ContainsRune(line, 0x02) {
			started = true
		}
	}
	log.Debug("Read serial data ended !")

	return parseFrame(lines)
}

// Parse every group of a frame. One group damaged on the wire rejects the whole frame: published
// without it, the frame would expose a series without linky_id and indexes at 0, which draws false
// points and spikes on the dashboards. A rejected frame publishes nothing for this scrape.
func parseFrame(lines []string) ([][]string, error) {
	var values [][]string
	damaged := 0
	for _, line := range lines {
		if strings.Trim(line, "\r\n\x02\x03") == "" {
			continue
		}
		if fields, ok := parseGroup(line); ok {
			values = append(values, fields)
		} else {
			damaged++
			log.Debugf("Invalid TIC group : %q", line)
		}
	}
	if damaged > 0 {
		return nil, fmt.Errorf("frame rejected : %d damaged TIC group(s)", damaged)
	}
	if len(values) == 0 {
		return nil, errors.New("frame rejected : no TIC group")
	}
	// A stray 0x02 byte on the wire starts the frame in its middle: every group read is valid, but the
	// meter id and the indexes that come first are missing. A frame starts with ADCO (historical) or
	// ADSC (standard), otherwise it is rejected.
	if values[0][0] != "ADCO" && values[0][0] != "ADSC" {
		return nil, fmt.Errorf("frame rejected : starts with %s instead of the meter id", values[0][0])
	}
	return values, nil
}

// Check a TIC group checksum. Historical mode sums the bytes up to the separator before the
// checksum excluded, standard mode includes it; both are tried so the mode does not matter.
func validChecksum(group string) bool {
	if len(group) < 3 {
		return false
	}
	want := group[len(group)-1]
	sum := func(part string) byte {
		total := 0
		for i := 0; i < len(part); i++ {
			total += int(part[i])
		}
		return byte(total&0x3F) + 0x20
	}
	return sum(group[:len(group)-2]) == want || sum(group[:len(group)-1]) == want
}

// Split a TIC group into label and values, without its checksum. A group with a bad checksum
// or fewer than a label and a value is rejected: a noisy line must not stop the exporter.
func parseGroup(line string) ([]string, bool) {
	group := strings.Trim(line, "\r\n\x02\x03")
	if !validChecksum(group) {
		return nil, false
	}
	fields := strings.FieldsFunc(group[:len(group)-1], func(r rune) bool { return r == 0x09 || r == ' ' })
	if len(fields) < 2 {
		return nil, false
	}
	return fields, true
}

// Return last serial Historical TIC
func (connector LinkyConnector) GetLastHistoricalTicValue() (*HistoricalTicValue, error) {
	lines, err := connector.readSerial()

	if err != nil {
		log.Errorf("Failed to read historical serial : %s", err)
		return nil, err
	}

	values := HistoricalTicValue{}
	for _, line := range lines {
		if len(line) < 2 {
			continue
		}
		values.ParseParam(line[0], line[1:])
	}

	return &values, nil
}

// Return last serial Standard TIC
func (connector LinkyConnector) GetLastStandardTicValue() (*StandardTicValue, error) {
	lines, err := connector.readSerial()

	if err != nil {
		log.Errorf("Failed to read standard serial : %s", err)
		return nil, err
	}

	values := StandardTicValue{}
	for _, line := range lines {
		if len(line) < 2 {
			continue
		}
		values.ParseParam(line[0], line[1:])
	}

	return &values, nil
}

// Parse parity from string to serial object
func ParseParity(value string) (parity serial.Parity) {
	switch value {
	case "ParityNone", "N":
		parity = serial.NoParity
		break
	case "ParityOdd", "O":
		parity = serial.OddParity
		break
	case "ParityEven", "E":
		parity = serial.EvenParity
		break
	case "ParityMark", "M":
		parity = serial.MarkParity
		break
	case "ParitySpace", "S":
		parity = serial.SpaceParity
		break
	default:
		log.Error(fmt.Errorf("Impossible to parse Parity named : %s", value))
		os.Exit(3)
	}
	return
}

// Parse stop bits from string to serial object
func ParseStopBits(value string) (stopBits serial.StopBits) {
	switch value {
	case "Stop1", "1":
		stopBits = serial.OneStopBit
		break
	case "Stop1Half", "15":
		stopBits = serial.OnePointFiveStopBits
		break
	case "Stop2", "2":
		stopBits = serial.TwoStopBits
		break
	default:
		log.Error(fmt.Errorf("Impossible to parse StopBits named : %s", value))
		os.Exit(3)
	}
	return
}
