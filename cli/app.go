package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type App struct {
	services map[string]Service
	aliases  map[string]string
}

type Service struct {
	Name        string
	Category    string
	Description string
	ComposePath string
	Env         []EnvVar
}

type EnvVar struct {
	Name         string
	Flag         string
	Description  string
	DefaultValue string
	Required     bool
}

type commandOptions struct {
	serviceList string
	volumes     bool
}

type runtimeConfig struct {
	options commandOptions
	values  map[string]string
}

type mapStringValue struct {
	values map[string]string
	key    string
}

func (v mapStringValue) String() string {
	return v.values[v.key]
}

func (v mapStringValue) Set(value string) error {
	v.values[v.key] = value
	return nil
}

func New() *App {
	services := serviceCatalog()
	aliases := map[string]string{
		"mongo":    "mongodb",
		"postgres": "postgresql",
		"pg":       "postgresql",
		"rmq":      "rabbitmq",
	}

	return &App{
		services: services,
		aliases:  aliases,
	}
}

func (a *App) Run(args []string) error {
	if len(args) == 0 {
		a.printGeneralHelp()
		return nil
	}

	command := args[0]
	switch command {
	case "up", "down", "config":
		return a.runComposeCommand(command, args[1:])
	case "services":
		a.printServices()
		return nil
	case "help":
		a.printHelpTopic(args[1:])
		return nil
	case "examples":
		a.printExamples()
		return nil
	case "-h", "--help":
		a.printGeneralHelp()
		return nil
	default:
		return fmt.Errorf("comando %q não é suportado. Use `dockers help` para ver as opções", command)
	}
}

func (a *App) runComposeCommand(command string, args []string) error {
	serviceArgs, flagArgs := splitServiceArgs(args)

	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(os.Stdout)

	opts := commandOptions{}
	fs.StringVar(&opts.serviceList, "services", "", "Lista de serviços separada por vírgula")
	if command == "down" {
		fs.BoolVar(&opts.volumes, "volumes", false, "Remove volumes nomeados junto com os containers")
	}

	values := map[string]string{}
	for _, service := range sortedServices(a.services) {
		for _, env := range service.Env {
			values[env.Name] = env.DefaultValue
			fs.Var(mapStringValue{
				values: values,
				key:    env.Name,
			}, env.Flag, env.Description)
		}
	}

	fs.Usage = func() {
		a.printCommandHelp(command)
	}

	if err := fs.Parse(flagArgs); err != nil {
		return err
	}

	selected, err := a.resolveServices(serviceArgs, opts.serviceList)
	if err != nil {
		return err
	}

	cfg := runtimeConfig{
		options: opts,
		values:  values,
	}

	for _, name := range selected {
		service := a.services[name]
		if err := validateServiceConfig(service, cfg.values); err != nil {
			return err
		}
		if err := a.execCompose(command, service, cfg); err != nil {
			return err
		}
	}

	return nil
}

func (a *App) execCompose(command string, service Service, cfg runtimeConfig) error {
	root, err := findProjectRoot()
	if err != nil {
		return err
	}

	composeFile := filepath.Join(root, filepath.FromSlash(service.ComposePath))
	args := []string{"compose", "-f", composeFile}

	switch command {
	case "up":
		args = append(args, "up", "-d")
	case "down":
		args = append(args, "down")
		if cfg.options.volumes {
			args = append(args, "--volumes")
		}
	case "config":
		args = append(args, "config")
	default:
		return fmt.Errorf("comando compose não suportado: %s", command)
	}

	cmd := exec.Command("docker", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.Env = buildCommandEnv(os.Environ(), service, cfg.values)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("falha ao executar docker para %s: %w", service.Name, err)
	}

	return nil
}

func (a *App) resolveServices(positional []string, list string) ([]string, error) {
	seen := map[string]bool{}
	selected := make([]string, 0)

	add := func(raw string) error {
		for _, item := range strings.Split(raw, ",") {
			name := strings.TrimSpace(item)
			if name == "" {
				continue
			}
			normalized, err := a.normalizeService(name)
			if err != nil {
				return err
			}
			if !seen[normalized] {
				seen[normalized] = true
				selected = append(selected, normalized)
			}
		}
		return nil
	}

	for _, item := range positional {
		if err := add(item); err != nil {
			return nil, err
		}
	}

	if list != "" {
		if err := add(list); err != nil {
			return nil, err
		}
	}

	if len(selected) == 0 {
		return nil, errors.New("nenhum serviço informado. Exemplo: `dockers up mongodb postgresql`")
	}

	return selected, nil
}

func (a *App) normalizeService(name string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if alias, ok := a.aliases[key]; ok {
		key = alias
	}
	if _, ok := a.services[key]; !ok {
		return "", fmt.Errorf("serviço %q não existe. Use `dockers services` para listar os suportados", name)
	}
	return key, nil
}

func (a *App) printGeneralHelp() {
	fmt.Println("dockers")
	fmt.Println("CLI para subir e parar stacks Docker de desenvolvimento.")
	fmt.Println()
	fmt.Println("Uso:")
	fmt.Println("  dockers <comando> [serviços] [flags]")
	fmt.Println()
	fmt.Println("Comandos:")
	fmt.Println("  up        Sobe um ou mais serviços")
	fmt.Println("  down      Para e remove um ou mais serviços")
	fmt.Println("  config    Mostra o compose resolvido para um ou mais serviços")
	fmt.Println("  services  Lista os serviços disponíveis")
	fmt.Println("  help      Mostra ajuda geral ou de um serviço")
	fmt.Println("  examples  Mostra exemplos práticos")
	fmt.Println()
	fmt.Println("Exemplos rápidos:")
	fmt.Println("  dockers up mongodb postgresql --mongodb-username admin --mongodb-password secret")
	fmt.Println("  dockers up --services mysql,rabbitmq --mysql-root-password root --rabbitmq-password guest")
	fmt.Println("  dockers down redis kafka --volumes")
}

func (a *App) printCommandHelp(command string) {
	fmt.Printf("Uso: dockers %s [serviços] [flags]\n\n", command)
	fmt.Println("Você pode informar os serviços de duas formas:")
	fmt.Println("  1. Como argumentos posicionais: dockers up mongodb redis")
	fmt.Println("  2. Com --services: dockers up --services mongodb,redis")
	fmt.Println()
	fmt.Println("Helpers disponíveis:")
	fmt.Println("  dockers services")
	fmt.Println("  dockers help <serviço>")
	fmt.Println("  dockers examples")
	fmt.Println()
	fmt.Println("Principais flags:")
	fmt.Println("  --services string     lista de serviços separada por vírgula")
	if command == "down" {
		fmt.Println("  --volumes             remove volumes nomeados")
	}
	fmt.Println()
	fmt.Println("Flags por serviço seguem o padrão --<serviço>-<config>.")
	fmt.Println("Exemplo: --postgresql-username app --postgresql-password secret")
}

func (a *App) printServices() {
	fmt.Println("Serviços disponíveis:")
	for _, service := range sortedServices(a.services) {
		fmt.Printf("  - %s (%s): %s\n", service.Name, service.Category, service.Description)
	}
}

func (a *App) printHelpTopic(args []string) {
	if len(args) == 0 {
		a.printGeneralHelp()
		return
	}

	name, err := a.normalizeService(args[0])
	if err != nil {
		fmt.Println(err.Error())
		return
	}

	service := a.services[name]
	fmt.Printf("%s\n", service.Name)
	fmt.Printf("Categoria: %s\n", service.Category)
	fmt.Printf("Descrição: %s\n", service.Description)
	fmt.Printf("Compose: %s\n", service.ComposePath)
	fmt.Println()
	fmt.Println("Flags suportadas:")
	for _, env := range service.Env {
		required := ""
		if env.Required {
			required = " [obrigatória]"
		}
		fmt.Printf("  --%s (padrão: %q)%s\n", env.Flag, env.DefaultValue, required)
		fmt.Printf("    %s\n", env.Description)
	}
}

func (a *App) printExamples() {
	fmt.Println("Exemplos:")
	fmt.Println("  dockers up mongodb --mongodb-username admin --mongodb-password secret --mongodb-database app")
	fmt.Println("  dockers up postgresql --postgresql-username postgres --postgresql-password postgres --postgresql-database app")
	fmt.Println("  dockers up mysql --mysql-root-password root --mysql-username app --mysql-password app --mysql-database app")
	fmt.Println("  dockers up rabbitmq --rabbitmq-username guest --rabbitmq-password guest --rabbitmq-vhost /")
	fmt.Println("  dockers up redis --redis-password secret")
	fmt.Println("  dockers up kafka --kafka-advertised-host localhost --kafka-port 9092")
	fmt.Println("  dockers up --services mongodb,redis,kafka")
	fmt.Println("  dockers config mysql")
	fmt.Println("  dockers down rabbitmq --volumes")
}

func splitServiceArgs(args []string) ([]string, []string) {
	services := make([]string, 0)
	flags := make([]string, 0)
	collectFlags := false

	for _, arg := range args {
		if collectFlags || strings.HasPrefix(arg, "-") {
			collectFlags = true
			flags = append(flags, arg)
			continue
		}
		services = append(services, arg)
	}

	return services, flags
}

func buildCommandEnv(base []string, service Service, values map[string]string) []string {
	env := append([]string{}, base...)
	for _, item := range service.Env {
		env = append(env, fmt.Sprintf("%s=%s", item.Name, values[item.Name]))
	}
	return env
}

func validateServiceConfig(service Service, values map[string]string) error {
	for _, env := range service.Env {
		if env.Required && strings.TrimSpace(values[env.Name]) == "" {
			return fmt.Errorf("flag --%s é obrigatória para o serviço %s", env.Flag, service.Name)
		}
	}
	return nil
}

func findProjectRoot() (string, error) {
	candidates := []string{}

	if explicitRoot := strings.TrimSpace(os.Getenv("DOCKER_ESSENTIALS_ROOT")); explicitRoot != "" {
		candidates = append(candidates, explicitRoot)
	}

	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, walkUp(cwd)...)
	}

	if exePath, err := os.Executable(); err == nil {
		candidates = append(candidates, walkUp(filepath.Dir(exePath))...)
	}

	seen := map[string]bool{}
	for _, candidate := range candidates {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if isProjectRoot(candidate) {
			return candidate, nil
		}
	}

	return "", errors.New("não encontrei a raiz do projeto. Execute o binário dentro do repositório ou defina DOCKER_ESSENTIALS_ROOT")
}

func walkUp(start string) []string {
	items := []string{}
	current := start

	for {
		items = append(items, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}

	return items
}

func isProjectRoot(path string) bool {
	required := []string{
		"go.mod",
		"cli",
		"dockers",
	}

	for _, item := range required {
		if _, err := os.Stat(filepath.Join(path, item)); err != nil {
			return false
		}
	}

	return true
}

func sortedServices(services map[string]Service) []Service {
	items := make([]Service, 0, len(services))
	for _, service := range services {
		items = append(items, service)
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})

	return items
}

func serviceCatalog() map[string]Service {
	return map[string]Service{
		"mongodb": {
			Name:        "mongodb",
			Category:    "databases",
			Description: "MongoDB com autenticação root e volume persistente.",
			ComposePath: "dockers/databases/mongodb/docker-compose.yml",
			Env: []EnvVar{
				{Name: "MONGODB_VERSION", Flag: "mongodb-version", Description: "Versão da imagem MongoDB", DefaultValue: "7"},
				{Name: "MONGODB_CONTAINER_NAME", Flag: "mongodb-container-name", Description: "Nome do container MongoDB", DefaultValue: "mongodb"},
				{Name: "MONGODB_PORT", Flag: "mongodb-port", Description: "Porta exposta do MongoDB", DefaultValue: "27017"},
				{Name: "MONGODB_USERNAME", Flag: "mongodb-username", Description: "Usuário root do MongoDB", DefaultValue: "admin", Required: true},
				{Name: "MONGODB_PASSWORD", Flag: "mongodb-password", Description: "Senha root do MongoDB", DefaultValue: "admin", Required: true},
				{Name: "MONGODB_DATABASE", Flag: "mongodb-database", Description: "Database inicial do MongoDB", DefaultValue: "app"},
			},
		},
		"postgresql": {
			Name:        "postgresql",
			Category:    "databases",
			Description: "PostgreSQL com credenciais parametrizadas e volume persistente.",
			ComposePath: "dockers/databases/postgresql/docker-compose.yml",
			Env: []EnvVar{
				{Name: "POSTGRESQL_VERSION", Flag: "postgresql-version", Description: "Versão da imagem PostgreSQL", DefaultValue: "16"},
				{Name: "POSTGRESQL_CONTAINER_NAME", Flag: "postgresql-container-name", Description: "Nome do container PostgreSQL", DefaultValue: "postgresql"},
				{Name: "POSTGRESQL_PORT", Flag: "postgresql-port", Description: "Porta exposta do PostgreSQL", DefaultValue: "5432"},
				{Name: "POSTGRESQL_USERNAME", Flag: "postgresql-username", Description: "Usuário do PostgreSQL", DefaultValue: "postgres", Required: true},
				{Name: "POSTGRESQL_PASSWORD", Flag: "postgresql-password", Description: "Senha do PostgreSQL", DefaultValue: "postgres", Required: true},
				{Name: "POSTGRESQL_DATABASE", Flag: "postgresql-database", Description: "Database inicial do PostgreSQL", DefaultValue: "app"},
			},
		},
		"mysql": {
			Name:        "mysql",
			Category:    "databases",
			Description: "MySQL com usuário de aplicação, root password e volume persistente.",
			ComposePath: "dockers/databases/mysql/docker-compose.yml",
			Env: []EnvVar{
				{Name: "MYSQL_VERSION", Flag: "mysql-version", Description: "Versão da imagem MySQL", DefaultValue: "8.4"},
				{Name: "MYSQL_CONTAINER_NAME", Flag: "mysql-container-name", Description: "Nome do container MySQL", DefaultValue: "mysql"},
				{Name: "MYSQL_PORT", Flag: "mysql-port", Description: "Porta exposta do MySQL", DefaultValue: "3306"},
				{Name: "MYSQL_ROOT_PASSWORD", Flag: "mysql-root-password", Description: "Senha do usuário root do MySQL", DefaultValue: "root", Required: true},
				{Name: "MYSQL_DATABASE", Flag: "mysql-database", Description: "Database inicial do MySQL", DefaultValue: "app"},
				{Name: "MYSQL_USERNAME", Flag: "mysql-username", Description: "Usuário de aplicação do MySQL", DefaultValue: "app", Required: true},
				{Name: "MYSQL_PASSWORD", Flag: "mysql-password", Description: "Senha do usuário de aplicação do MySQL", DefaultValue: "app", Required: true},
			},
		},
		"rabbitmq": {
			Name:        "rabbitmq",
			Category:    "messaging",
			Description: "RabbitMQ com painel de management habilitado.",
			ComposePath: "dockers/messaging/rabbitmq/docker-compose.yml",
			Env: []EnvVar{
				{Name: "RABBITMQ_VERSION", Flag: "rabbitmq-version", Description: "Versão da imagem RabbitMQ", DefaultValue: "3.13-management"},
				{Name: "RABBITMQ_CONTAINER_NAME", Flag: "rabbitmq-container-name", Description: "Nome do container RabbitMQ", DefaultValue: "rabbitmq"},
				{Name: "RABBITMQ_PORT", Flag: "rabbitmq-port", Description: "Porta AMQP do RabbitMQ", DefaultValue: "5672"},
				{Name: "RABBITMQ_MANAGEMENT_PORT", Flag: "rabbitmq-management-port", Description: "Porta do painel web do RabbitMQ", DefaultValue: "15672"},
				{Name: "RABBITMQ_USERNAME", Flag: "rabbitmq-username", Description: "Usuário do RabbitMQ", DefaultValue: "guest", Required: true},
				{Name: "RABBITMQ_PASSWORD", Flag: "rabbitmq-password", Description: "Senha do RabbitMQ", DefaultValue: "guest", Required: true},
				{Name: "RABBITMQ_VHOST", Flag: "rabbitmq-vhost", Description: "Virtual host padrão do RabbitMQ", DefaultValue: "/"},
			},
		},
		"redis": {
			Name:        "redis",
			Category:    "cache",
			Description: "Redis com append only e senha opcional.",
			ComposePath: "dockers/cache/redis/docker-compose.yml",
			Env: []EnvVar{
				{Name: "REDIS_VERSION", Flag: "redis-version", Description: "Versão da imagem Redis", DefaultValue: "7"},
				{Name: "REDIS_CONTAINER_NAME", Flag: "redis-container-name", Description: "Nome do container Redis", DefaultValue: "redis"},
				{Name: "REDIS_PORT", Flag: "redis-port", Description: "Porta exposta do Redis", DefaultValue: "6379"},
				{Name: "REDIS_PASSWORD", Flag: "redis-password", Description: "Senha do Redis. Deixe vazio para sem autenticação", DefaultValue: ""},
			},
		},
		"kafka": {
			Name:        "kafka",
			Category:    "messaging",
			Description: "Kafka single-node em modo KRaft para desenvolvimento local.",
			ComposePath: "dockers/messaging/kafka/docker-compose.yml",
			Env: []EnvVar{
				{Name: "KAFKA_VERSION", Flag: "kafka-version", Description: "Versão da imagem Kafka", DefaultValue: "3.8"},
				{Name: "KAFKA_CONTAINER_NAME", Flag: "kafka-container-name", Description: "Nome do container Kafka", DefaultValue: "kafka"},
				{Name: "KAFKA_PORT", Flag: "kafka-port", Description: "Porta exposta do Kafka", DefaultValue: "9092"},
				{Name: "KAFKA_ADVERTISED_HOST", Flag: "kafka-advertised-host", Description: "Host anunciado pelo broker", DefaultValue: "localhost"},
				{Name: "KAFKA_AUTO_CREATE_TOPICS", Flag: "kafka-auto-create-topics", Description: "Cria tópicos automaticamente", DefaultValue: "true"},
				{Name: "KAFKA_NUM_PARTITIONS", Flag: "kafka-num-partitions", Description: "Quantidade padrão de partições", DefaultValue: "1"},
				{Name: "KAFKA_LOG_RETENTION_HOURS", Flag: "kafka-log-retention-hours", Description: "Horas de retenção dos logs", DefaultValue: "168"},
				{Name: "KAFKA_CLUSTER_ID", Flag: "kafka-cluster-id", Description: "Cluster ID do modo KRaft", DefaultValue: "MkU3OEVBNTcwNTJENDM2Qk"},
				{Name: "KAFKA_ALLOW_PLAINTEXT", Flag: "kafka-allow-plaintext", Description: "Permite listener plaintext", DefaultValue: "yes"},
			},
		},
	}
}
