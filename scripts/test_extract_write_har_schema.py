import json
import unittest

from extract_write_har_schema import summarize, identify, body_shape

class TestHARWriteSchema(unittest.TestCase):
    def test_known_routes_and_origin(self):
        valid = [
            ("https://apigw.sberdisk.ru/files/create", "create_folder"),
            ("https://apigw.sberdisk.ru/files/rename/123", "rename"),
            ("https://apigw.sberdisk.ru/files/delete", "delete"),
            ("https://apigw.sberdisk.ru/files/move", "move"),
            ("https://apigw.sberdisk.ru/files/copy", "copy"),
            ("https://upload.sberdisk.ru/upload/multisessions", "begin_upload"),
            ("https://upload.sberdisk.ru/upload/file/uuid-123", "upload_file"),
        ]
        for url, expected in valid:
            self.assertEqual(identify(url)[0], expected)
        for url in [
            "http://apigw.sberdisk.ru/files/create",
            "https://apigw.sberdisk.ru.evil.test/files/create",
            "https://apigw.sberdisk.ru:bad/files/create",
            "https://apigw.sberdisk.ru/files/rename/../delete",
            "https://apigw.sberdisk.ru/upload/multisessions",
            "https://apigw.sberdisk.ru/upload/file/uuid-123",
            "https://upload.sberdisk.ru/files/create",
            "https://upload.sberdisk.ru/upload/file/../../test",
            "https://other.test/files/create",
        ]:
            self.assertIsNone(identify(url), url)

    def test_discard_all_original_secret_values(self):
        secret = "SECRET-JWT-COMPLETELY-NOT-FOR-OUTPUT"
        filename = "user-private-file-STOP-DO-NOT-LOG.txt"
        har = {"log":{"entries":[{
            "request":{
                "method":"POST",
                "url":"https://apigw.sberdisk.ru/files/create?token="+secret,
                "headers":[{"name":"Cookie","value":"Authorization="+secret}],
                "cookies":[{"name":"Authorization","value":secret}],
                "postData":{"mimeType":"application/json","text":json.dumps({
                    "name":filename,"parent":"/private/"+secret,
                    "token":secret,"nested":{"folder":filename, "length":12},
                    "items":[{"filename":filename,"size":123}]})
                }
            },
            "response":{"status":201,"content":{"mimeType":"application/json","text":json.dumps({
                "data":{"id":456,"name":filename, "authorization":secret}})
            }}
        }]}}
        result = {"records":summarize(har)}
        encoded = json.dumps(result,ensure_ascii=False)
        self.assertNotIn(secret,encoded)
        self.assertNotIn(filename,encoded)
        self.assertNotIn("Authorization=",encoded)
        self.assertEqual(result["records"][0]["endpoint"],"/files/create")
        self.assertEqual(result["records"][0]["status"],201)
        self.assertEqual(result["records"][0]["request_shape"]["name"],"string")
        self.assertNotIn("token",result["records"][0]["request_shape"])

    def test_multipart_only_names_not_payloads(self):
        example = {"mimeType":"multipart/form-data; boundary=PRIVATE-BOUNDARY", "params":[
            {"name":"field","value":"SECRET-VALUE","fileName":"SECRET-NAME"},
            {"name":"authorization","value":"SECRET-TOKEN"}
        ]}
        self.assertEqual(body_shape(example),{"field":"form-field"})
        self.assertNotIn("SECRET",json.dumps(body_shape(example)))

if __name__=="__main__":
    unittest.main()
