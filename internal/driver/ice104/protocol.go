package ice104

import (
	"strings"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
)

// IEC 60870-5-104 type identifiers and helpers used by the driver. Values are
// taken from the protocol stack instead of being duplicated as magic numbers.
const (
	typeM_SP_NA_1 = byte(asdu.M_SP_NA_1)
	typeM_DP_NA_1 = byte(asdu.M_DP_NA_1)
	typeM_ST_NA_1 = byte(asdu.M_ST_NA_1)
	typeM_BO_NA_1 = byte(asdu.M_BO_NA_1)
	typeM_ME_NA_1 = byte(asdu.M_ME_NA_1)
	typeM_ME_NB_1 = byte(asdu.M_ME_NB_1)
	typeM_ME_NC_1 = byte(asdu.M_ME_NC_1)
	typeM_IT_NA_1 = byte(asdu.M_IT_NA_1)
	typeM_SP_TB_1 = byte(asdu.M_SP_TB_1)
	typeM_DP_TB_1 = byte(asdu.M_DP_TB_1)
	typeM_ST_TB_1 = byte(asdu.M_ST_TB_1)
	typeM_ME_TF_1 = byte(asdu.M_ME_TF_1)
	typeM_IT_TB_1 = byte(asdu.M_IT_TB_1)

	typeC_SC_NA_1 = byte(asdu.C_SC_NA_1)
	typeC_DC_NA_1 = byte(asdu.C_DC_NA_1)
	typeC_RC_NA_1 = byte(asdu.C_RC_NA_1)
	typeC_SE_NA_1 = byte(asdu.C_SE_NA_1)
	typeC_SE_NB_1 = byte(asdu.C_SE_NB_1)
	typeC_SE_NC_1 = byte(asdu.C_SE_NC_1)
	typeC_BO_NA_1 = byte(asdu.C_BO_NA_1)
)

var typeIDByName = map[string]byte{
	"M_SP_NA_1": typeM_SP_NA_1,
	"M_DP_NA_1": typeM_DP_NA_1,
	"M_ST_NA_1": typeM_ST_NA_1,
	"M_BO_NA_1": typeM_BO_NA_1,
	"M_ME_NA_1": typeM_ME_NA_1,
	"M_ME_NB_1": typeM_ME_NB_1,
	"M_ME_NC_1": typeM_ME_NC_1,
	"M_IT_NA_1": typeM_IT_NA_1,
	"M_SP_TB_1": typeM_SP_TB_1,
	"M_DP_TB_1": typeM_DP_TB_1,
	"M_ST_TB_1": typeM_ST_TB_1,
	"M_ME_TF_1": typeM_ME_TF_1,
	"M_IT_TB_1": typeM_IT_TB_1,
	"C_SC_NA_1": typeC_SC_NA_1,
	"C_DC_NA_1": typeC_DC_NA_1,
	"C_RC_NA_1": typeC_RC_NA_1,
	"C_SE_NA_1": typeC_SE_NA_1,
	"C_SE_NB_1": typeC_SE_NB_1,
	"C_SE_NC_1": typeC_SE_NC_1,
	"C_BO_NA_1": typeC_BO_NA_1,
}

// resolveTypeID maps a point's Group/DataType to a monitor-direction TI.
func resolveTypeID(group, dataType string) byte {
	if id, ok := typeIDByName[strings.ToUpper(strings.TrimSpace(group))]; ok {
		return id
	}
	switch strings.ToUpper(strings.TrimSpace(dataType)) {
	case "BOOL", "BIT":
		return typeM_SP_NA_1
	case "INT16", "UINT16":
		return typeM_ME_NB_1
	case "INT32", "UINT32":
		return typeM_IT_NA_1
	default:
		return typeM_ME_NC_1
	}
}

// resolveCommandTypeID maps a point to a control-direction TI.
func resolveCommandTypeID(group, dataType string) byte {
	if id, ok := typeIDByName[strings.ToUpper(strings.TrimSpace(group))]; ok && isCommandType(id) {
		return id
	}
	switch strings.ToUpper(strings.TrimSpace(dataType)) {
	case "BOOL", "BIT":
		return typeC_SC_NA_1
	case "INT16", "UINT16":
		return typeC_SE_NB_1
	case "INT32", "UINT32":
		return typeC_BO_NA_1
	default:
		return typeC_SE_NC_1
	}
}

func isCommandType(typeID byte) bool {
	return typeID >= typeC_SC_NA_1 && typeID <= typeC_BO_NA_1
}

// baseTypeID collapses time-tagged monitor types onto untagged ones so that
// spontaneous SOE frames refresh the same cache entry as interrogation data.
func baseTypeID(typeID byte) byte {
	switch typeID {
	case typeM_SP_TB_1:
		return typeM_SP_NA_1
	case typeM_DP_TB_1:
		return typeM_DP_NA_1
	case typeM_ST_TB_1:
		return typeM_ST_NA_1
	case typeM_ME_TF_1:
		return typeM_ME_NC_1
	case typeM_IT_TB_1:
		return typeM_IT_NA_1
	default:
		return typeID
	}
}
