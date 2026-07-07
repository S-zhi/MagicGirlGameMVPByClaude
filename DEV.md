# 项目初始化
1. 初始化Go环境

```bash 
go mod init [module-name]
```
2. 整理当前的包依赖

```bash
go mod tidy 
```

# Kitex 脚手架代码生成

1. 更新服务端代码 
```bash
cd src
kitex -module magic-girl-game -service game.v1.GameService idl/service.thrift
```



# TODO

1. CozeLoop 上报数据