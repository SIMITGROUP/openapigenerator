package helper

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	log "github.com/sirupsen/logrus"
)

// consolidate all routes and route's handles
func PrepareRoutes() {

	for path, pathmethods := range Doc.Paths {

		req := make(map[string]Model_RequestSetting)
		if pathmethods.Get != nil {
			req["GET"] = getPathSetting("GET", path, pathmethods.Get)
		}
		if pathmethods.Post != nil {
			req["POST"] = getPathSetting("POST", path, pathmethods.Post)
		}
		if pathmethods.Put != nil {
			req["PUT"] = getPathSetting("PUT", path, pathmethods.Put)
		}
		if pathmethods.Delete != nil {
			req["DELETE"] = getPathSetting("DELETE", path, pathmethods.Delete)
		}
		if pathmethods.Head != nil {
			req["HEAD"] = getPathSetting("HEAD", path, pathmethods.Head)
		}
		if pathmethods.Patch != nil {
			req["PATCH"] = getPathSetting("PATCH", path, pathmethods.Patch)
		}
		if pathmethods.Options != nil {
			req["OPTIONS"] = getPathSetting("OPTIONS", path, pathmethods.Options)
		}
		if pathmethods.Trace != nil {
			req["TRACE"] = getPathSetting("TRACE", path, pathmethods.Trace)
		}
		AllRoutes[path] = Model_Routes{
			Path:            path,
			RequestSettings: req,
		}
	}
}

func getPathSetting(methodtype string, path string, op *openapi3.Operation) Model_RequestSetting {
	log.Info(methodtype, " ", path)
	rsetting := Model_RequestSetting{
		Summary:       op.Summary,
		Path:          path,
		Method:        methodtype,
		Description:   op.Description,
		Securities:    GetSecurityMiddleware(methodtype, path, op),
		RequestHandle: GetRequestHandle(methodtype, path, op),
	}
	return rsetting
}

func GetRequestHandle(methodtype string, path string, op *openapi3.Operation) Model_RequestHandle {

	if op.OperationID == "" {
		log.Fatal(methodtype, path, " undefine operationId schema RequestBodies")
	}
	log.Info("    Handle: ", op.OperationID)

	requestobj, ok := AllRequestHandles[op.OperationID]
	if ok {
		//do nothing
		log.Fatal("operationId ", op.OperationID, " has been declared.")
		return requestobj
	} else {

		//get this handle request body (object)
		requestbody := GetRequestBodySetting(methodtype, path, op)
		//get this handle parameters (array)
		paras := GetParameters(methodtype, path, op)

		//get this handle return data (object)
		// httpstatus, contenttype, responseschema, responsetype, headers := GetResponseSchema(methodtype, path, op)
		handle := GetHandleSchema(methodtype, path, op, paras, requestbody)
		// handle := Model_RequestHandle{
		// 	HandleName:     op.OperationID,
		// 	ResponseSchema: responseschema,
		// 	ResponseType:   responsetype,
		// 	Parameters:     paras,
		// 	RequestBodies:  requestbody,
		// 	Headers:        headers,
		// 	HttpStatusCode: httpstatus,
		// 	ContentType:    contenttype,
		// 	Description:    op.Description,
		// 	Summary:        op.Summary,
		// }
		AllRequestHandles[op.OperationID] = handle
		return handle
	}
}

// SortedKeys returns the keys of m in order. The order of a map is random, and
// the same document shall always generate the same code.
func SortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// isUsable reports if a handle can be generated for the content: its schema is a
// $ref, or an array of $ref.
func isUsable(mediatype *openapi3.MediaType) bool {
	if mediatype == nil || mediatype.Schema == nil {
		return false
	}
	schema := mediatype.Schema
	if schema.Ref != "" {
		return true
	}
	return schema.Value.Type == "array" && schema.Value.Items != nil && schema.Value.Items.Ref != ""
}

// selectStatusCode returns the lowest http status which starts with firstdigit.
// A status with a usable schema is preferred, because the handle needs one.
func selectStatusCode(responses openapi3.Responses, firstdigit string) (string, bool) {
	selected := ""
	for _, code := range SortedKeys(responses) {
		if _, err := strconv.Atoi(code); err != nil || !strings.HasPrefix(code, firstdigit) {
			continue
		}
		content := responses[code].Value.Content
		if isUsable(content[selectContentType(content)]) {
			return code, true
		}
		if selected == "" {
			selected = code
		}
	}
	return selected, selected != ""
}

// selectContentType returns application/json if it has a usable schema,
// otherwise the first content type by name which has one.
func selectContentType(content openapi3.Content) string {
	if isUsable(content["application/json"]) {
		return "application/json"
	}
	contenttypes := SortedKeys(content)
	for _, contenttype := range contenttypes {
		if isUsable(content[contenttype]) {
			return contenttype
		}
	}
	if len(contenttypes) > 0 {
		return contenttypes[0]
	}
	return ""
}

func getHeaders(responseheaders openapi3.Headers) []Model_Header {
	headers := []Model_Header{}
	for _, headername := range SortedKeys(responseheaders) {
		headersetting := responseheaders[headername]
		header := Model_Header{
			Name:        headername,
			Description: headersetting.Value.Description,
		}
		if headersetting.Value.Schema != nil {
			header.Type = headersetting.Value.Schema.Value.Type
			header.Example = headersetting.Value.Schema.Value.Example
		}
		headers = append(headers, header)
	}
	return headers
}

func GetHandleSchema(methodtype string, path string, op *openapi3.Operation, paras map[string]Model_Parameter, requestbody Model_RequestBody) Model_RequestHandle {

	//default value

	//ok return
	httpstatus := 200
	responsetype := "object"
	responseschema := Model_SchemaSetting{}
	headers := []Model_Header{}
	selectedcontenttype := "application/json"

	//failed return
	errhttpstatus := 400
	errresponsetype := ""
	errresponseschema := Model_SchemaSetting{}
	errheaders := []Model_Header{}
	errcontenttype := "application/json"

	//prepare success schema
	successcode, success_done := selectStatusCode(op.Responses, "2")
	if success_done {
		log.Info("        status : ", successcode)
		statusconfig := op.Responses[successcode]
		httpstatus, _ = strconv.Atoi(successcode)
		headers = getHeaders(statusconfig.Value.Headers)
		if contenttype := selectContentType(statusconfig.Value.Content); contenttype != "" {
			log.Info("            content type : ", contenttype)
			selectedcontenttype = contenttype
		}
		responseschema, responsetype = GetSchemaInfoFromStatusCode(op, httpstatus, selectedcontenttype)
	}

	//prepare failed schema
	errorcode, error_done := selectStatusCode(op.Responses, "4")
	if error_done {
		log.Info("        status : ", errorcode)
		statusconfig := op.Responses[errorcode]
		errhttpstatus, _ = strconv.Atoi(errorcode)
		errheaders = getHeaders(statusconfig.Value.Headers)
		if contenttype := selectContentType(statusconfig.Value.Content); contenttype != "" {
			log.Info("            content type : ", contenttype)
			errcontenttype = contenttype
		}
		errresponseschema, errresponsetype = GetSchemaInfoFromStatusCode(op, errhttpstatus, errcontenttype)
	}

	if selectedcontenttype == "" {
		log.Fatal("        undefine resonse content type, example application/json, text/html,text/plain\nrefer https://developer.mozilla.org/en-US/docs/Web/HTTP/Basics_of_HTTP/MIME_types/Common_types")
	}
	// contentSchema := op.Responses.Get(selectedstatus).Value.Content.Get(selectedcontenttype).Schema
	// if contentSchema.Ref != "" {
	// 	log.Info("        response schema name: ", contentSchema.Ref)
	// 	schemaname := GetTypeNameFromRef(contentSchema.Ref)
	// 	schema = AllSchemas[schemaname]
	// } else if contentSchema.Value.Type == "array" && contentSchema.Value.Items.Ref != "" {
	// 	schemaname := GetTypeNameFromRef(contentSchema.Value.Items.Ref)
	// 	schema = AllSchemas[schemaname]
	// 	responsetype = "array"
	// } else {
	// 	log.Fatal("        undefined response schema $ref")
	// }

	if success_done == false {
		log.Fatal("        Undefine http status 2xx")
	}
	if error_done == false {
		log.Fatal("        Undefine http status 4xx")
	}

	handle := Model_RequestHandle{
		HandleName: op.OperationID,

		Description:   op.Description,
		Summary:       op.Summary,
		Parameters:    paras,
		RequestBodies: requestbody,

		Headers:        headers,
		HttpStatusCode: httpstatus,
		ResponseType:   responsetype,
		ResponseSchema: responseschema,
		ContentType:    selectedcontenttype,

		ErrHeaders:        errheaders,
		ErrHttpStatusCode: errhttpstatus,
		ErrResponseType:   errresponsetype,
		ErrResponseSchema: errresponseschema,
		ErrContentType:    errcontenttype,
	}
	return handle
}

func GetSchemaInfoFromStatusCode(op *openapi3.Operation, statuscode int, contenttype string) (Model_SchemaSetting, string) {
	var schema Model_SchemaSetting
	responsetype := "object"
	content := op.Responses.Get(statuscode).Value.Content.Get(contenttype)
	if content == nil || content.Schema == nil {
		log.Fatal("        undefined response schema for http status ", statuscode)
	}
	contentSchema := content.Schema
	if contentSchema.Ref != "" {
		log.Info("        response schema name: ", contentSchema.Ref)
		schemaname := GetTypeNameFromRef(contentSchema.Ref)
		schema = AllSchemas[schemaname]

	} else if contentSchema.Value.Type == "array" && contentSchema.Value.Items.Ref != "" {
		schemaname := GetTypeNameFromRef(contentSchema.Value.Items.Ref)
		schema = AllSchemas[schemaname]
		responsetype = "array"
	} else {
		log.Fatal("        undefined response schema $ref")
	}
	return schema, responsetype
}
func GetResponseSchema(methodtype string, path string, op *openapi3.Operation) (int, string, Model_SchemaSetting, string, []Model_Header) {
	//default
	responsetype := "string"
	selectedstatus := 0
	selectedcontenttype := ""
	headers := []Model_Header{}
	schema := Model_SchemaSetting{}
	log.Info("    Process Response: ", methodtype, " ", path)

	//only get 1st http status and first content type
	for httpstatuscode, statusconfig := range op.Responses {
		log.Info("        status : ", httpstatuscode)
		selectedstatus, _ = strconv.Atoi(httpstatuscode)

		for headername, headersetting := range statusconfig.Value.Headers {
			header := Model_Header{
				Name:        headername,
				Description: headersetting.Value.Description,
				Type:        headersetting.Value.Schema.Value.Type,
				Example:     headersetting.Value.Schema.Value.Example,
			}
			headers = append(headers, header)

			_, _ = headername, headersetting
		}
		for contenttype, contentobj := range statusconfig.Value.Content {
			log.Info("            content type : ", contenttype)
			selectedcontenttype = contenttype
			_ = contentobj
			break
		}
		if Left(httpstatuscode, 1) == "2" {
			break
		}
	}

	if selectedstatus == 0 {
		log.Fatal("        undefine http responses, example: '2xx','3xx','4xx','5xx'")
	}
	if selectedcontenttype == "" {
		log.Fatal("        undefine resonse content type, example application/json, text/html,text/plain\nrefer https://developer.mozilla.org/en-US/docs/Web/HTTP/Basics_of_HTTP/MIME_types/Common_types")
	}
	contentSchema := op.Responses.Get(selectedstatus).Value.Content.Get(selectedcontenttype).Schema
	if contentSchema.Ref != "" {
		log.Info("        response schema name: ", contentSchema.Ref)
		schemaname := GetTypeNameFromRef(contentSchema.Ref)
		schema = AllSchemas[schemaname]
	} else if contentSchema.Value.Type == "array" && contentSchema.Value.Items.Ref != "" {
		schemaname := GetTypeNameFromRef(contentSchema.Value.Items.Ref)
		schema = AllSchemas[schemaname]
		responsetype = "array"
	} else {
		log.Fatal("        undefined response schema $ref")
	}

	return selectedstatus, selectedcontenttype, schema, responsetype, headers
}
func GetRequestBodySetting(methodtype string, path string, op *openapi3.Operation) Model_RequestBody {
	log.Info("        request body: ", op.RequestBody)
	requestBody := Model_RequestBody{}

	//op.RequestBody.Ref
	if op.RequestBody != nil {

		content := op.RequestBody.Value

		if content == nil {
			log.Fatal("        request body empty")
		}
		if content.Content == nil {
			log.Fatal("        request body undefine content")
		}
		for contenttype, contentsetting := range content.Content {
			log.Debug("          prepare: ", contenttype)
			contentref := contentsetting.Schema.Ref
			if contentref == "" {
				log.Fatal("        undefined response schema $ref")
			}
		}
		defaultcontenttype := selectContentType(content.Content)
		//&& content.Get("application/json").Schema.Ref != ""
		ref := content.Content.Get(defaultcontenttype).Schema.Ref
		if ref == "" {
			log.Info("            request body schema name: ", ref)
		}

		requestBody.Description = op.RequestBody.Value.Description
		requestBody.Required = op.RequestBody.Value.Required
		schemaname := GetTypeNameFromRef(ref)

		requestBody.RequestSchema = AllSchemas[schemaname]

	} // else {
	// 	log.Fatal("        undefined response schema $ref")
	// }

	return requestBody

}

func GetSecurityMiddleware(methodtype string, path string, op *openapi3.Operation) map[string]Model_SecuritySchemaSetting {

	securityrules := map[string]Model_SecuritySchemaSetting{}
	if op.Security != nil {
		log.Info("    Security middleware: ")
		for _, securitysetting := range *op.Security {
			for authname, authsetting := range securitysetting {
				/*limitation authsetting in path temporary ignore*/
				securityrules[authname] = AllSecuritySchemes[authname]

				log.Info("        ", authname)
				_ = authsetting
			}
		}
	}
	return securityrules
}
func GetParameters(methodtype string, path string, op *openapi3.Operation) map[string]Model_Parameter {
	log.Info("        parameters: ")
	paras := map[string]Model_Parameter{}
	for _, psetting := range op.Parameters {
		pname := psetting.Value.Name
		ptype := psetting.Value.Schema.Value.Type
		prequired := psetting.Value.Required
		pstorein := LowerCaseFirst(psetting.Value.In)
		if pstorein == "cookie" {
			log.Fatal("parameter ", pname, " store in cookie which is not supported")
		}

		if VerifyKeyname(pname) == false {
			log.Fatal("Invalid parameter ", pname, ", it should only consist character a-z without special character and spacing")
		}

		examplestr := fmt.Sprintf("%v", psetting.Value.Schema.Value.Example)

		log.Warn("            ", pname, ": ", ptype,
			", IN: ", pstorein,
			", Required: ", prequired, ", example: ", examplestr)
		paras[psetting.Value.Name] = Model_Parameter{
			StoreIn:         psetting.Value.In,
			Required:        psetting.Value.Required,
			Deprecated:      psetting.Value.Deprecated,
			AllowEmptyValue: psetting.Value.AllowEmptyValue,
			Example:         examplestr,
		}
		// } else {
		// psetting.Value
		// }

	}
	return paras
}

// prepare handles of each request type
// also consolidate all route's request handle (function) into single registry (Allhandles)

// func getRouteSetting(methodtype string, path string, op *openapi3.Operation) Model_RouteSetting {
// 	securityrules := map[string]Model_SecuritySchemaSetting{}
// 	if op.OperationID == "" {
// 		log.Fatal(methodtype, " ", path, " undefine operationId")
// 	}
// 	if op.Security == nil {
// 		//no midleware
// 	} else {

// 		for _, securitysetting := range *op.Security {
// 			for authname, _ := range securitysetting {

// 				/*limitation not yet support securities setting in path setting yet*/
// 				securityrules[authname] = Model_SecuritySchemaSetting{}
// 			}
// 		}

// 	}

// 	schemaobj := GetSchemaFromRef(op.RequestBody.Ref)

// 	rsetting := Model_RouteSetting{
// 		Summary:     op.Summary,
// 		Description: op.Description,
// 		RouteHandle: Model_RouteHandleSetting{
// 			HandleName:     op.OperationID,
// 			ResponseSchema: schemaobj,
// 		},
// 		Securities: securityrules,
// 	}
// 	paras := map[string]Model_Parameter{}
// 	for _, psetting := range op.Parameters {
// 		if psetting.Ref == "" {
// 			paras[psetting.Value.Name] = Model_Parameter{
// 				StoreIn:         psetting.Value.In,
// 				Required:        psetting.Value.Required,
// 				Deprecated:      psetting.Value.Deprecated,
// 				AllowEmptyValue: psetting.Value.AllowEmptyValue,
// 			}
// 		}

// 	}

// 	rsetting.RouteHandle.Parameters = paras
// 	return rsetting
// }
