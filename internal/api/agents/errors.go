package agents

import "errors"

var (
	errInvalidApprovalPolicy  = errors.New("invalid approval policy")
	errObjectTypeRequired     = errors.New("object type is required")
	errDuplicateObjectType    = errors.New("duplicate object type")
	errInvalidPermissionLevel = errors.New("invalid permission level")
)
