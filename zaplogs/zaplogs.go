package zaplogs

import (
	"context"
	"fmt"
	"time"

	"github.com/cpusoft/goutil/conf"
	"github.com/cpusoft/goutil/convert"
	"github.com/cpusoft/goutil/logutil"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var logger *zap.Logger
var sugaredLogger *zap.SugaredLogger

// var sugarLogger := logger.Sugar()
// var sugarLogger
func init() {

	var logLevelStr string
	logLevel := conf.DefaultString("logs::level", "LevelDebug")

	//DEBUG<INFO<WARN<ERROR<FATAL
	switch logLevel {
	case "LevelEmergency":
		fallthrough
	case "LevelAlert":
		fallthrough
	case "LevelCritical":
		fallthrough
	case "LevelError":
		logLevelStr = "error"
	case "LevelWarning":
		logLevelStr = "warn"
	case "LevelNotice":
		fallthrough
	case "LevelInformational":
		logLevelStr = "info"
	case "LevelDebug":
		logLevelStr = "debug"
	}

	logPathName := logutil.GetLogPathName("json")
	fmt.Println(logPathName)
	lc := logConfig{
		Level:      logLevelStr, // DEBUG<INFO<WARN<ERROR
		FileName:   logPathName,
		MaxSize:    conf.DefaultInt("logs::maxsize", 1000),
		MaxAge:     conf.DefaultInt("logs::maxage", 365),
		MaxBackups: conf.DefaultInt("logs::maxbackups", 365),
	}
	err := initLogger(lc)
	if err != nil {
		fmt.Println(err)
	}
	// L()：获取全局logger
	logger = zap.L()
	sugaredLogger = logger.Sugar()
}

type logConfig struct {
	Level      string `json:"level"`       // Level 最低日志等级，DEBUG<INFO<WARN<ERROR<FATAL 例如：info-->收集info等级以上的日志
	FileName   string `json:"file_name"`   // FileName 日志文件位置
	MaxSize    int    `json:"max_size"`    // MaxSize 进行切割之前，日志文件的最大大小(MB为单位)，默认为100MB
	MaxAge     int    `json:"max_age"`     // MaxAge 是根据文件名中编码的时间戳保留旧日志文件的最大天数。
	MaxBackups int    `json:"max_backups"` // MaxBackups 是要保留的旧日志文件的最大数量。默认是保留所有旧的日志文件（尽管 MaxAge 可能仍会导致它们被删除。）
}

// 负责设置 encoding 的日志格式
func getEncoder() zapcore.Encoder {
	// 获取一个指定的的EncoderConfig，进行自定义
	encodeConfig := zap.NewProductionEncoderConfig()

	// 设置每个日志条目使用的键。如果有任何键为空，则省略该条目的部分。

	// 序列化时间。eg: 2022-09-01T19:11:35.921+0800
	encodeConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	// "time":"2022-09-01T19:11:35.921+0800"
	encodeConfig.TimeKey = "time"
	// 将Level序列化为全大写字符串。例如，将info level序列化为INFO。
	encodeConfig.EncodeLevel = zapcore.CapitalLevelEncoder
	// 以 package/file:行 的格式 序列化调用程序，从完整路径中删除除最后一个目录外的所有目录。
	// no use caller, just call zaplog.go ** line
	encodeConfig.EncodeCaller = zapcore.ShortCallerEncoder
	return zapcore.NewJSONEncoder(encodeConfig)
}

// 负责日志写入的位置
func getLogWriter(filename string, maxsize, maxBackup, maxAge int) zapcore.WriteSyncer {
	lumberJackLogger := &lumberjack.Logger{
		Filename:   filename,  // 文件位置
		MaxSize:    maxsize,   // 进行切割之前,日志文件的最大大小(MB为单位)
		MaxAge:     maxAge,    // 保留旧文件的最大天数
		MaxBackups: maxBackup, // 保留旧文件的最大个数
		Compress:   false,     // 是否压缩/归档旧文件
	}
	// AddSync 将 io.Writer 转换为 WriteSyncer。
	// 它试图变得智能：如果 io.Writer 的具体类型实现了 WriteSyncer，我们将使用现有的 Sync 方法。
	// 如果没有，我们将添加一个无操作同步。

	return zapcore.AddSync(lumberJackLogger)
}

// initLogger 初始化Logger
func initLogger(lCfg logConfig) (err error) {
	// 获取日志写入位置
	writeSyncer := getLogWriter(lCfg.FileName, lCfg.MaxSize, lCfg.MaxBackups, lCfg.MaxAge)

	// 3. 包装为**异步写入器**（核心替代方案）
	asyncWriter := &zapcore.BufferedWriteSyncer{
		WS:            writeSyncer,
		Size:          256 * 1024,      // 256KB 缓冲区
		FlushInterval: 1 * time.Second, // 每1秒强制刷新
	}

	// 获取日志编码格式
	encoder := getEncoder()

	// 获取日志最低等级，即>=该等级，才会被写入。
	var l = new(zapcore.Level)
	err = l.UnmarshalText([]byte(lCfg.Level))
	if err != nil {
		fmt.Println("initLogger(): UnmarshalText Level fail:", lCfg.Level)
		return
	}

	// 创建一个将日志写入 asyncWriter 的核心。
	lowLevelCore := zapcore.NewCore(
		encoder,
		asyncWriter, // >= lCfg.Level  异步缓存写入
		l)

	highLevelCore := zapcore.NewCore(
		encoder,
		writeSyncer,    // 直接写入
		zap.ErrorLevel, // 只处理 Error 及以上
	)
	core := zapcore.NewTee(highLevelCore, lowLevelCore)

	logger = zap.New(core,
		//zap.AddCaller(),
		zap.AddStacktrace(zap.ErrorLevel))

	// 替换zap包中全局的logger实例，后续在其他包中只需使用zap.L()调用即可
	zap.ReplaceGlobals(logger)
	return
}

type Field = zap.Field

/*
Example:

	 m:=make(map[string]string)
	 m["ownerId"]="1001"
	 m["ownerName"]="beijing-user1"
	 m["opUserId"]="2002"
	 m["opUserName"]="beijing-user2"
	 m["traceId"]="550e8400-e29b-41d4-a716-446655440000"
	 m["opLogId"]="3003"

		claims := CustomJwtClaims{
				Infos:   m,
				RegisteredClaims: jwt.RegisteredClaims{
					ExpiresAt: jwt.NewNumericDate(time.Now().Add(2 * time.Hour)), //过期时间
					NotBefore: jwt.NewNumericDate(time.Now()),//生效时间（立即生效）
					IssuedAt:  jwt.NewNumericDate(time.Now()),//签发时间
				},
			}
*/
// same as in jwtutil.go
// same as in zaplogs.go
type CustomClaims struct {
	Infos                map[string]interface{} `json:"infos,omitempty"` // 自定义信息
	jwt.RegisteredClaims                        // 内嵌标准的声明
}

// same as in jwtutil.go
// same as in zaplogs.go
const JWT_CTX_CustomClaims_Infos = "CustomClaims.Infos"

// DONOT use DebugArgs() in appendZap() to avoid infinite loop, because DebugArgs() will call appendZap() again, and then DebugArgs() will call appendZap() again, and so on, which will cause stack overflow.
func appendZap(ctx context.Context) (fields []Field) {
	fields = make([]Field, 0)
	if ctx == nil {
		return fields
	}
	cc := ctx.Value(JWT_CTX_CustomClaims_Infos)
	if cc == nil {
		return fields
	}
	m, ok := cc.(map[string]interface{})
	if !ok {
		return fields
	}
	for key, value := range m {
		fields = append(fields, zap.String(key, convert.ToString(value)))
	}
	return fields
}

// DONOT use DebugArgs() in appendZap() to avoid infinite loop, because DebugArgs() will call appendZap() again, and then DebugArgs() will call appendZap() again, and so on, which will cause stack overflow.
func appendInterface(ctx context.Context) (args []interface{}) {
	args = make([]interface{}, 0)
	if ctx == nil {
		return args
	}

	cc := ctx.Value(JWT_CTX_CustomClaims_Infos)
	if cc == nil {
		return args
	}

	m, ok := cc.(map[string]interface{})
	if !ok {
		return args
	}
	for key, value := range m {
		args = append(args, key, value)
	}
	return args
}

// Debug in zapFields("msg", zap.String("aa","bb"), zap.Int("id",33)) -> ["aa","bb","id",33]
func DebugFields(ctx context.Context, msg string, fields ...Field) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.DebugLevel) {
	if !logger.Core().Enabled(zap.DebugLevel) {
		return
	}
	fields = append(fields, appendZap(ctx)...)
	logger.Debug(msg, fields...)
}

// Debug in Args("msg", "aaa","bbb", "id",33) -> ["aa","bb","id",33]
func DebugArgs(ctx context.Context, msg string, args ...interface{}) {
	// SugaredLogger 通常有 Level() 方法或可以直接检查
	//if !sugaredLogger.Desugar().Core().Enabled(zap.DebugLevel) {
	if !logger.Core().Enabled(zap.DebugLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	len := len(args) % 2
	if len != 0 {
		args = append(args, " ")
	}
	sugaredLogger.Debugw(msg, args...)
}

// Debug in Line("msg","aaa","bbb", "id",33) -> msg aaa bbb id  33
func DebugLine(ctx context.Context, msg string, args ...interface{}) {
	// SugaredLogger 通常有 Level() 方法或可以直接检查
	//if !sugaredLogger.Desugar().Core().Enabled(zap.DebugLevel) {
	if !logger.Core().Enabled(zap.DebugLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	sugaredLogger.Debugw(msg + " " + convert.Interfaces2String(args))
}

// Warn in zapFields("msg", zap.String("aa","bb"), zap.Int("id",33)) -> ["aa","bb","id",33]
func WarnFields(ctx context.Context, msg string, fields ...Field) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.WarnLevel) {
	if !logger.Core().Enabled(zap.WarnLevel) {
		return
	}
	fields = append(fields, appendZap(ctx)...)
	logger.Warn(msg, fields...)
}

// Warn in Args("msg", "aaa","bbb", "id",33) -> ["aa","bb","id",33]
func WarnArgs(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.WarnLevel) {
	if !logger.Core().Enabled(zap.WarnLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	len := len(args) % 2
	if len != 0 {
		args = append(args, " ")
	}
	sugaredLogger.Warnw(msg, args...)
}

// Warn in Line("msg","aaa","bbb", "id",33) -> msg aaa bbb id  33
func WarnLine(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.WarnLevel) {
	if !logger.Core().Enabled(zap.WarnLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	sugaredLogger.Warnw(msg + " " + convert.Interfaces2String(args))
}

// Info in zapFields("msg", zap.String("aa","bb"), zap.Int("id",33)) -> ["aa","bb","id",33]
func InfoFields(ctx context.Context, msg string, fields ...Field) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.InfoLevel) {
	if !logger.Core().Enabled(zap.InfoLevel) {
		return
	}
	fields = append(fields, appendZap(ctx)...)
	logger.Info(msg, fields...)
}

// Info wit Args("msg", "aaa","bbb", "id",33) -> ["aa","bb","id",33]
func InfoArgs(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.InfoLevel) {
	if !logger.Core().Enabled(zap.InfoLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	len := len(args) % 2
	if len != 0 {
		args = append(args, " ")
	}
	sugaredLogger.Infow(msg, args...)
}

// Info in Line("msg","aaa","bbb", "id",33) -> msg aaa bbb id 33
func InfoLine(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.InfoLevel) {
	if !logger.Core().Enabled(zap.InfoLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	sugaredLogger.Infow(msg + " " + convert.Interfaces2String(args))
}

// Error in zapFields("msg", zap.String("aa","bb"), zap.Int("id",33)) -> ["aa","bb","id",33]
func ErrorFields(ctx context.Context, msg string, fields ...Field) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.ErrorLevel) {
	if !logger.Core().Enabled(zap.ErrorLevel) {
		return
	}
	fields = append(fields, appendZap(ctx)...)
	logger.Error(msg, fields...)
}

// Error wit Args("msg", "aaa","bbb", "id",33) -> ["aa","bb","id",33]
func ErrorArgs(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.ErrorLevel) {
	if !logger.Core().Enabled(zap.ErrorLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	len := len(args) % 2
	if len != 0 {
		args = append(args, " ")
	}
	sugaredLogger.Errorw(msg, args...)
}

// Error in Line("msg","aaa","bbb", "id",33) -> msg aaa bbb id  33
func ErrorLine(ctx context.Context, msg string, args ...interface{}) {
	//if !sugaredLogger.Desugar().Core().Enabled(zap.ErrorLevel) {
	if !logger.Core().Enabled(zap.ErrorLevel) {
		return
	}
	args = append(args, appendInterface(ctx)...)
	sugaredLogger.Errorw(msg + " " + convert.Interfaces2String(args))
}

func ForceSync() {
	sugaredLogger.Sync()
	logger.Sync()
}

func DeferSync() {
	logger.Sync()
	sugaredLogger.Sync()
}
