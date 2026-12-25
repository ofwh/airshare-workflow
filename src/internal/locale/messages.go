package locale

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

var chinese = systemChinese()

func Text(en string) string {
	if chinese {
		if zh, ok := translations[en]; ok {
			return zh
		}
	}
	return en
}

func Format(en string, args ...any) string { return fmt.Sprintf(Text(en), args...) }

func Reason(err error) string {
	message := err.Error()
	switch message {
	case "No matching share":
		return Text("Content unavailable")
	case "The clipboard contains no text":
		return Text("Clipboard is empty")
	case "Enter your bucket, access ID and secret key", "S3_PATH_STYLE must be auto, 1 or 0":
		return Text("Invalid storage settings")
	case "Expected UTF-8 text. Send binary data as a file":
		return Text("Unsupported content type")
	}
	if _, ok := translations[message]; ok {
		return Text(message)
	}
	for _, prefix := range []string{
		"Content uploaded but devices.json was not updated. Run air-share reindex",
		"Content deleted but devices.json was not updated. Run air-share reindex",
		"Cannot read devices.json",
		"Invalid device entry in devices.json",
		"Invalid share record for device",
		"Invalid device ID file at",
		"Cannot remove legacy device record",
	} {
		if strings.HasPrefix(message, prefix) {
			return Text(prefix)
		}
	}
	var status interface{ HTTPStatusCode() int }
	var network net.Error
	switch {
	case errors.As(err, &status) && status.HTTPStatusCode() != 0:
		switch status.HTTPStatusCode() {
		case 401, 403:
			return Text("Check your S3 credentials and permissions")
		case 404:
			return Text("Bucket or shared item not found")
		case 412:
			return Text("This share has changed. Refresh and try again")
		}
		return Format("Storage service error (HTTP %d)", status.HTTPStatusCode())
	case errors.As(err, &network) && network.Timeout():
		return Text("Connection timed out")
	case errors.As(err, &network):
		return Text("Connection failed")
	case errors.Is(err, os.ErrNotExist):
		return Text("File not found")
	case errors.Is(err, os.ErrPermission):
		return Text("Permission denied")
	}
	return Text("Check your settings and try again")
}

var translations = map[string]string{
	"Clipboard write failed · %s":               "写入剪贴板失败 · %s",
	"Decryption failed · %s":                    "解密失败 · %s",
	"Copy to clipboard":                         "写入剪贴板",
	"Download files":                            "下载文件",
	"Invalid storage settings":                  "存储配置有误",
	"Unsupported content type":                  "不支持的内容类型",
	"Delete shared content":                     "删除分享内容",
	"Files":                                     "文件",
	"Clipboard text":                            "剪贴板文本",
	"files":                                     "文件",
	"Unable to decrypt":                         "无法解密",
	"Invalid file batch":                        "文件批次不完整或格式无效",
	"Save the files instead of copying as text": "请下载这些文件，无法作为文本复制",
	"Copy files without mixing other clipboard items": "请单独复制文件，不要混合其他类型的内容",
	"Sharing content…":                                "正在分享内容…",
	"Downloading files…":                              "正在下载文件…",
	"Content shared":                                  "内容已分享",
	"Copied to clipboard":                             "已写入剪贴板",
	"Files downloaded to %s":                          "文件已下载到 %s",
	"Device list updated":                             "设备列表已更新",
	"Share content removed":                           "分享内容已删除",
	"Sharing failed · %s":                             "分享失败 · %s",
	"Download failed · %s":                            "下载失败 · %s",
	"Deletion failed · %s":                            "删除失败 · %s",
	"Index update failed · %s":                        "设备列表更新失败 · %s",
	"AirShare failed · %s":                            "操作失败 · %s",
	"Uploading":                                       "正在上传",
	"Downloading":                                     "正在下载",
	"text":                                            "文本",
	"file":                                            "文件",
	"locked":                                          "已锁定的内容",
	"Preparing transfer…":                             "正在准备传输…",
	"Finishing…":                                      "即将完成…",
	"%s of %s  ·  %s":                                 "%s / %s  ·  %s",
	"Share content":                                   "分享内容",
	"Shared content":                                  "分享列表",
	"Share clipboard text, images or files":           "分享剪贴板中的文本、图片或文件",
	"Browse content shared by your devices":           "查看各设备的分享内容",
	"Share files":                                     "分享文件",
	"Share file contents as text":                     "分享文件中的文本",
	"Enter a file path":                               "输入文件路径",
	"Refresh device list":                             "刷新设备列表",
	"Find existing shares in this folder":             "查找此文件夹中的共享内容",
	"Show device ID":                                  "查看设备 ID",
	"Unknown command":                                 "未知命令",
	"Use share, ls, save, copy, device, delete or reindex": "可用命令为 share、ls、save、copy、device、delete、reindex",
	"No shared content":                                                        "暂无分享内容",
	"Share content with AirShare first":                                        "先通过 AirShare 分享内容",
	"Confirm deletion · %s":                                                    "确认删除 · %s",
	"Check your encryption password":                                           "请检查加密密码",
	"No matching content":                                                      "未找到匹配内容",
	"Search by device name or ID":                                              "按设备名或 ID 搜索",
	"Loading failed":                                                           "加载失败",
	"Folders are not supported":                                                "暂不支持文件夹",
	"The upload exceeds 5 GiB":                                                 "上传内容超过 5 GiB",
	"Enter a device ID":                                                        "请输入设备 ID",
	"The clipboard contains no text":                                           "剪贴板中没有文本",
	"The clipboard contains no readable text or image":                         "剪贴板中没有可读取的文本或图片",
	"The clipboard is too large. Send the original file instead":               "剪贴板内容过大，请发送原文件",
	"Not enough memory to read the clipboard":                                  "内存不足，无法读取剪贴板",
	"Cannot read the copied file. Copy it again in Finder":                     "无法读取文件，请在访达中重新复制",
	"Cannot read the copied file path":                                         "无法读取文件路径",
	"Cannot convert the clipboard image to PNG":                                "无法将剪贴板图片转换为 PNG",
	"Clipboard is empty":                                                       "剪贴板为空",
	"The clipboard changed. Try sending again":                                 "剪贴板已变化，请重新发送",
	"File size exceeds the limit":                                              "文件大小超出限制",
	"Unsupported filename":                                                     "不支持此文件名",
	"Enter the encryption password":                                            "请输入加密密码",
	"Incorrect password":                                                       "密码错误",
	"Cannot read this share. Check the encryption settings":                    "无法读取共享内容，请检查加密设置",
	"Damaged share header":                                                     "共享数据头已损坏",
	"Invalid filename":                                                         "文件名无效",
	"Expected UTF-8 text. Send binary data as a file":                          "仅支持 UTF-8 文本，请将二进制内容作为文件发送",
	"Too many files with the same name":                                        "同名文件过多",
	"Invalid or excessively long shared folder":                                "共享文件夹路径无效或过长",
	"Remove . and .. segments from the shared folder":                          "请移除共享路径中的 . 和 .. 目录",
	"Enter an endpoint such as s3.example.org or https://s3.example.org":       "请输入有效的服务地址，例如 s3.example.org",
	"Enter your bucket, access ID and secret key":                              "请填写存储桶、访问 ID 和密钥",
	"S3_PATH_STYLE must be auto, 1 or 0":                                       "S3_PATH_STYLE 必须为 auto、1 或 0",
	"Enter the full 32-character device ID":                                    "请输入完整的 32 位设备 ID",
	"The S3 path exceeds 1024 bytes":                                           "S3 路径超过 1024 字节",
	"A newer share has replaced this upload":                                   "本次上传已被更新的共享内容替换",
	"Invalid share metadata":                                                   "共享内容的元数据无效",
	"No matching share":                                                        "未找到匹配的共享内容",
	"This share has changed. Refresh and try again":                            "共享内容已更新，请刷新后重试",
	"Share metadata changed. Refresh or run air-share reindex":                 "共享信息已变化，请刷新或重建设备索引",
	"The JSON file does not belong to this device":                             "记录与设备不匹配",
	"Device record changed. Refresh and try again":                             "设备记录已更新，请刷新后重试",
	"Content unavailable":                                                      "内容已失效",
	"Invalid encrypted metadata":                                               "加密元数据无效",
	"Share metadata mismatch":                                                  "共享信息不匹配",
	"Enter a valid device name":                                                "请输入有效的设备名",
	"LOCALAPPDATA is missing":                                                  "未设置 LOCALAPPDATA",
	"devices.json exceeds the 8 MiB limit":                                     "设备索引超过 8 MiB",
	"Invalid or unsupported devices.json":                                      "设备索引无效或版本不受支持",
	"devices.json is busy. Retry or run air-share reindex":                     "设备索引繁忙，请重试或重建索引",
	"Content uploaded but devices.json was not updated. Run air-share reindex": "内容已上传，但设备列表未更新，请重建索引",
	"Content deleted but devices.json was not updated. Run air-share reindex":  "内容已删除，但设备列表未更新，请重建索引",
	"Cannot read devices.json":                                                 "无法读取设备索引",
	"Invalid device entry in devices.json":                                     "设备索引中的记录无效",
	"Invalid share record for device":                                          "设备共享记录无效",
	"Invalid device ID file at":                                                "设备 ID 文件无效",
	"Cannot remove legacy device record":                                       "无法删除旧设备记录",
	"Check your S3 credentials and permissions":                                "请检查 S3 凭据和访问权限",
	"Bucket or shared item not found":                                          "找不到存储桶或共享内容",
	"Storage service error (HTTP %d)":                                          "存储服务错误（HTTP %d）",
	"Connection timed out":                                                     "连接超时",
	"Connection failed":                                                        "连接失败",
	"File not found":                                                           "文件不存在",
	"Permission denied":                                                        "权限不足",
	"Check your settings and try again":                                        "请检查设置后重试",
}
