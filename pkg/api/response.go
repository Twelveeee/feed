package api

// 错误码定义
const (
	ErrCodeSuccess      = 0    // 成功
	ErrCodeBadRequest   = 1001 // 请求参数错误
	ErrCodeInternal     = 1002 // 内部错误
	ErrCodeNotFound     = 1003 // 资源不存在
	ErrCodeUnauthorized = 1004 // 未授权
)

// Response 统一响应结构
type Response struct {
	Errno  int         `json:"errno"`
	Errmsg string      `json:"errmsg"`
	Data   interface{} `json:"data,omitempty"`
}

// SuccessResponse 成功响应
func SuccessResponse(data interface{}) Response {
	return Response{
		Errno:  ErrCodeSuccess,
		Errmsg: "success",
		Data:   data,
	}
}

// ErrorResponse 错误响应
func ErrorResponse(errno int, errmsg string) Response {
	return Response{
		Errno:  errno,
		Errmsg: errmsg,
		Data:   nil,
	}
}

// BadRequestResponse 请求参数错误响应
func BadRequestResponse(errmsg string) Response {
	return Response{
		Errno:  ErrCodeBadRequest,
		Errmsg: errmsg,
		Data:   nil,
	}
}

// InternalErrorResponse 内部错误响应
func InternalErrorResponse(errmsg string) Response {
	return Response{
		Errno:  ErrCodeInternal,
		Errmsg: errmsg,
		Data:   nil,
	}
}
